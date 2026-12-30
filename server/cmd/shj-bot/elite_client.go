package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/botpolicy"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// The client side of shj-bot elite: what a player's client knows (own
// position by prediction and corrections, the other entities' moves,
// cooldowns, casts, resources), kept from the frames the session applies.
// It is the dev host port of the local range recheck bot
// (cmd/shj-gameserver range_recheck_bot_test.go); timestamps compare on
// the world clock (session.serverNowMs), not this machine's.

// eliteEvent is one world event and the server time of its tick.
type eliteEvent struct {
	at int64
	ev *pb.WorldEvent
}

type eliteErr struct {
	skill string
	code  pb.ErrorCode
}

type eliteClient struct {
	s    *session
	snap *pb.WorldSnapshot

	me       uint64
	pos      geom.Pt
	speed    int64
	moving   bool
	from, to geom.Pt
	moveAt   time.Time
	dashAt   int64
	dashLand geom.Pt

	mp, mpMax, hp, hpMax int64
	ents                 map[uint64]geom.Pt
	views                map[uint64]eliteView
	readyAt              map[string]int64
	lockedUntil          int64
	lastCast             *pb.CastStarted
	stunned              bool
	rids                 map[string]string
	errs                 []eliteErr
	log                  []eliteEvent
	corrections          []*pb.PositionCorrection
}

func newEliteClient(s *session) *eliteClient {
	c := &eliteClient{s: s, ents: map[uint64]geom.Pt{}, views: map[uint64]eliteView{}, readyAt: map[string]int64{}, rids: map[string]string{}}
	s.onFrame = c.onFrame
	return c
}

// now is the world clock estimate, Unix ms.
func (c *eliteClient) now() int64 { return c.s.serverNowMs() }

// pump handles the frames that arrive within d.
func (c *eliteClient) pump(ctx context.Context, d time.Duration) error {
	tm := time.NewTimer(d)
	defer tm.Stop()
	for {
		select {
		case m := <-c.s.c.in:
			c.s.handle(m)
		case <-c.s.c.closed:
			c.s.drain()
			return fmt.Errorf("%w: %v (notice %s)", errConnClosed, c.s.c.closeErr(), c.s.disconnected)
		case <-tm.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (c *eliteClient) onFrame(m inbound) {
	env := m.env
	if e := env.GetError(); e != nil {
		c.errs = append(c.errs, eliteErr{skill: c.rids[env.GetRequestId()], code: e.GetCode()})
	}
	if w := env.GetWorldSnapshot(); w != nil {
		c.onSnapshot(w)
	}
	if u := env.GetWorldTickUpdate(); u != nil && !c.s.awaitingSnapshot() {
		c.onTick(u)
	}
}

func (c *eliteClient) onSnapshot(w *pb.WorldSnapshot) {
	c.snap = w
	self := w.GetSelf()
	c.me, c.pos, c.moving = self.GetEntityId(), ptOfV(self.GetPosition()), false
	c.speed, c.mp, c.mpMax, c.hp, c.hpMax = self.GetEffectiveMoveSpeedMmS(), self.GetMp(), self.GetMpMax(), self.GetHp(), self.GetHpMax()
	for _, cd := range self.GetCooldowns() {
		c.readyAt[cd.GetSkillId()] = cd.GetReadyAtUnixMs()
	}
	clear(c.ents)
	clear(c.views)
	for _, e := range w.GetVisible() {
		c.enter(e)
	}
}

func (c *eliteClient) enter(e *pb.EntityAppearance) {
	id := e.GetRef().GetEntityId()
	c.ents[id] = ptOfV(e.GetMove().GetPosition())
	c.views[id] = eliteView{kind: e.GetRef().GetKind(), template: e.GetTemplateId(), node: e.GetRealmNode(), hpMax: e.GetHpMax(),
		alive: e.GetLifeState() == pb.LifeState_LIFE_STATE_ALIVE || e.GetLifeState() == pb.LifeState_LIFE_STATE_UNSPECIFIED}
}

func (c *eliteClient) onTick(u *pb.WorldTickUpdate) {
	for _, e := range u.GetEntered() {
		c.enter(e)
	}
	for _, l := range u.GetLeft() {
		delete(c.ents, l.GetEntityId())
		delete(c.views, l.GetEntityId())
	}
	for _, m := range u.GetMoves() {
		c.ents[m.GetEntityId()] = ptOfV(m.GetPosition())
	}
	if cr := u.GetCorrection(); cr != nil {
		c.corrections = append(c.corrections, cr)
		c.pos, c.moving = ptOfV(cr.GetPosition()), false
	}
	for _, ev := range u.GetEvents() {
		c.log = append(c.log, eliteEvent{at: u.GetServerTimeUnixMs(), ev: ev})
		c.onEvent(ev)
	}
}

func (c *eliteClient) onEvent(ev *pb.WorldEvent) {
	switch {
	case ev.GetCooldownSync() != nil:
		for _, cd := range ev.GetCooldownSync().GetCooldowns() {
			c.readyAt[cd.GetSkillId()] = cd.GetReadyAtUnixMs()
		}
	case ev.GetCastStarted() != nil && ev.GetCastStarted().GetCasterEntityId() == c.me:
		c.onOwnCast(ev.GetCastStarted())
	case ev.GetSkillResolved() != nil && ev.GetSkillResolved().GetCasterEntityId() == c.me &&
		ev.GetSkillResolved().GetOutcome() == pb.CastOutcome_CAST_OUTCOME_CANCELLED:
		c.lockedUntil = 0
	case ev.GetResourceSync() != nil && ev.GetResourceSync().GetEntityId() == c.me:
		r := ev.GetResourceSync()
		c.hp, c.hpMax = r.GetHp(), r.GetHpMax()
		// Only the private sync carries MP; the bar update everyone who sees
		// the bot gets has MP 0 and must not wipe it (world_combat.proto).
		if r.GetMpMax() > 0 {
			c.mp, c.mpMax = r.GetMp(), r.GetMpMax()
		}
	case ev.GetDamageDealt() != nil && ev.GetDamageDealt().GetTargetEntityId() == c.me:
		c.hp = ev.GetDamageDealt().GetTargetHpAfter()
	case ev.GetEntityDied() != nil:
		if v, ok := c.views[ev.GetEntityDied().GetEntityId()]; ok {
			v.alive = false
			c.views[ev.GetEntityDied().GetEntityId()] = v
		}
	case ev.GetMoveLockSync() != nil:
		c.stunned = slices.ContainsFunc(ev.GetMoveLockSync().GetReasons(), func(r pb.MoveLockReason) bool {
			return r == pb.MoveLockReason_MOVE_LOCK_REASON_HARD_CONTROL || r == pb.MoveLockReason_MOVE_LOCK_REASON_NOT_ALIVE
		})
	case ev.GetAttributesSync() != nil && ev.GetAttributesSync().GetEffectiveMoveSpeedMmS() > 0:
		c.speed = ev.GetAttributesSync().GetEffectiveMoveSpeedMmS()
	}
}

func (c *eliteClient) onOwnCast(cs *pb.CastStarted) {
	c.lastCast = cs
	c.lockedUntil = cs.GetRecoveryEndUnixMs()
	if d := c.skill(cs.GetSkillId()); d != nil && cs.GetWarning() != nil &&
		(d.GetMovement() == pb.SkillMovement_SKILL_MOVEMENT_DASH || d.GetMovement() == pb.SkillMovement_SKILL_MOVEMENT_DASH_TO_TARGET) {
		// a displacement skill's warning is drawn at its predicted landing (DEC-2026-140②)
		c.dashLand, c.dashAt = ptOfV(cs.GetWarning().GetOrigin()), cs.GetCommitAtUnixMs()
	}
}

func (c *eliteClient) skill(id string) *pb.SkillDisplay {
	for _, s := range c.snap.GetSelf().GetSkills() {
		if s.GetSkillId() == id {
			return s
		}
	}
	return nil
}

func ptOfV(v *pb.Vec2) geom.Pt { return geom.Pt{X: int64(v.GetXMm()), Y: int64(v.GetYMm())} }

// at is the predicted own position.
func (c *eliteClient) at() geom.Pt {
	if c.dashAt > 0 && c.now() >= c.dashAt {
		c.pos, c.moving, c.dashAt = c.dashLand, false, 0
	}
	if !c.moving {
		return c.pos
	}
	d := botpolicy.Isqrt(geom.Dist2(c.from, c.to))
	gone := c.speed * time.Since(c.moveAt).Milliseconds() / 1000
	if d == 0 || gone >= d {
		c.pos, c.moving = c.to, false
		return c.pos
	}
	c.pos = geom.Pt{X: c.from.X + (c.to.X-c.from.X)*gone/d, Y: c.from.Y + (c.to.Y-c.from.Y)*gone/d}
	return c.pos
}

func (c *eliteClient) walk(to geom.Pt) {
	from := c.at()
	c.s.sendPath([]geom.Pt{to}, from)
	c.from, c.to, c.moveAt, c.moving = from, to, time.Now(), true
}

func (c *eliteClient) stop() {
	p := c.at()
	c.s.moveSeq++
	c.s.c.send(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: c.s.moveSeq, ReportedPosition: vec(p)}}})
	c.moving = false
}

// cast submits skill on target, facing it like a client does.
func (c *eliteClient) cast(skill string, target uint64) {
	c.s.castSeq++
	rid := requestID()
	c.rids[rid] = skill
	sub := &pb.SkillSubmit{CastSeq: c.s.castSeq, SkillId: skill, TargetEntityId: target}
	if at, ok := c.ents[target]; ok {
		sub.Facing = &pb.Direction{AngleMdeg: botpolicy.AngleTo(c.at(), at)}
	}
	c.s.c.send(&pb.Envelope{RequestId: rid, Payload: &pb.Envelope_SkillSubmit{SkillSubmit: sub}})
}

func (c *eliteClient) cancelCast(seq uint32) {
	c.s.c.send(&pb.Envelope{Payload: &pb.Envelope_SkillCancel{SkillCancel: &pb.SkillCancel{CastSeq: seq}}})
}

// assetCommand sends an asset command and waits for its result.
func (c *eliteClient) assetCommand(ctx context.Context, ac *pb.AssetCommand) (*pb.AssetCommandResult, error) {
	ac.RequestId, ac.ConfigHashSeen, ac.ClientBuild = requestID(), c.s.configHash, c.s.cfg.build
	var res *pb.AssetCommandResult
	var refused pb.ErrorCode
	prev := c.s.onFrame
	c.s.onFrame = func(m inbound) {
		prev(m)
		if r := m.env.GetAssetCommandResult(); r != nil && (r.GetRequestId() == ac.GetRequestId() || m.env.GetRequestId() == ac.GetRequestId()) {
			res = r
		}
		if e := m.env.GetError(); e != nil && m.env.GetRequestId() == ac.GetRequestId() {
			refused = e.GetCode()
		}
	}
	defer func() { c.s.onFrame = prev }()
	c.s.c.send(&pb.Envelope{RequestId: ac.GetRequestId(), Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}})
	err := c.s.until(ctx, 15*time.Second, func() bool { return res != nil || refused != pb.ErrorCode_ERROR_CODE_UNSPECIFIED })
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: %w", ac.GetOperation(), err)
	case refused != pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return nil, fmt.Errorf("%s: 拒绝 %s", ac.GetOperation(), codeName(refused))
	}
	return res, nil
}
