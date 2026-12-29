//go:build shjrange

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// A headless player client of the range recheck (P2-A10 ISS-375, P2-F04):
// it enters over the no-login entry and WebSocket like the D15 tests, keeps
// what a client knows (own position by prediction and corrections, the
// other entities' moves, cooldowns, casts, resources) and records every
// world event with its tick's server time.

// startRangeProcT starts the range like startRange but keeps the process,
// so the test can call the world's GM commands as the character's own
// range session (range-local-<character>, P1-D15).
func startRangeProcT(t *testing.T, env map[string]string) (*rangeProc, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	getenv := hideStores(getenvOf(env))
	s, err := loadRangeSettings(getenv)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	r, err := newRangeProc(ctx, s, log.New(os.Stderr, slog.LevelWarn))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	ready, done := make(chan addrs, 1), make(chan error, 1)
	go func() { done <- r.serve(ctx, func(a addrs) { ready <- a }) }()
	select {
	case a := <-ready:
		t.Cleanup(func() { cancel(); <-done })
		return r, a.game.String()
	case err := <-done:
		cancel()
		t.Fatalf("range did not start: %v", err)
	case <-time.After(120 * time.Second):
		cancel()
		t.Fatal("range did not start within 120 s")
	}
	return nil, ""
}

// gmOf is the character's own range GM session and the world.
func gmOf(r *rangeProc, char string) (*world.Service, port.GMCaller) {
	return r.core.Load().a.world, port.GMCaller{SessionID: rangeGMPrefix + char, Operator: rangeNodeID}
}

// tickEvent is one world event and the server time of its tick.
type tickEvent struct {
	at int64
	ev *pb.WorldEvent
}

type rbot struct {
	t    *testing.T
	c    *websocket.Conn
	in   chan *pb.Envelope
	char string
	r    *rangeProc
	snap *pb.WorldSnapshot
	wmu  sync.Mutex
	wseq uint64

	seq     uint64
	castSeq uint32
	moveSeq uint32

	me       uint64
	pos      geom.Pt
	speed    int64
	moving   bool
	from     geom.Pt
	to       geom.Pt
	moveAt   time.Time
	dashAt   int64 // own dash commit, server ms; 0 = none pending
	dashLand geom.Pt

	mp, mpMax, hp, hpMax int64
	ents                 map[uint64]geom.Pt
	hpMaxOf              map[uint64]int64 // HP max of the entities that entered view
	readyAt              map[string]int64 // cooldown ends, server ms
	lockedUntil          int64            // own cast's recovery end, server ms
	lastCast             *pb.CastStarted
	stunned              bool
	rids                 map[string]string // request ID → skill
	errs                 []skillErr
	log                  []tickEvent
	corrections          []*pb.PositionCorrection
}

type skillErr struct {
	at    int64
	skill string
	code  pb.ErrorCode
}

// enterBot takes the no-login entry and enters the range.
func enterBot(t *testing.T, game string) *rbot {
	t.Helper()
	res, err := http.Post("http://"+game+rangeEnterPath, "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var e rangeEntryT
	if res.StatusCode != http.StatusOK || json.Unmarshal(b, &e) != nil || e.Ticket == "" {
		t.Fatalf("enter %d %s", res.StatusCode, b)
	}
	c, _, err := websocket.Dial(context.Background(), "ws://"+game+e.GatewayPath,
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {smokeOrigin}}})
	if err != nil {
		t.Fatal(err)
	}
	c.SetReadLimit(1 << 24)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); _ = c.CloseNow() })
	bot := &rbot{t: t, c: c, in: make(chan *pb.Envelope, 4096), char: e.CharacterID, ents: map[uint64]geom.Pt{}, hpMaxOf: map[uint64]int64{},
		readyAt: map[string]int64{}, rids: map[string]string{}}
	go bot.read(ctx)
	go bot.heartbeat(ctx)
	bot.send(&pb.Envelope{ProtocolVersion: 2, Payload: &pb.Envelope_HandshakeRequest{
		HandshakeRequest: &pb.HandshakeRequest{ProtocolVersion: 2, ClientBuild: "range-recheck", ConnectionTicket: e.Ticket}}})
	bot.until(10*time.Second, func(env *pb.Envelope) bool { return env.GetHandshakeResponse() != nil })
	bot.send(&pb.Envelope{ProtocolVersion: 2, Payload: &pb.Envelope_EnterWorldRequest{EnterWorldRequest: &pb.EnterWorldRequest{}}})
	bot.until(15*time.Second, func(env *pb.Envelope) bool {
		return env.GetWorldSnapshot().GetReason() == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE
	})
	return bot
}

func (b *rbot) read(ctx context.Context) {
	defer close(b.in)
	for {
		_, data, err := b.c.Read(ctx)
		if err != nil {
			return
		}
		env := &pb.Envelope{}
		if proto.Unmarshal(data, env) == nil {
			b.in <- env
		}
	}
}

func (b *rbot) heartbeat(ctx context.Context) {
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			b.send(&pb.Envelope{ProtocolVersion: 2, Payload: &pb.Envelope_Heartbeat{
				Heartbeat: &pb.Heartbeat{ClientTimeUnixMs: time.Now().UnixMilli()}}})
		}
	}
}

// send stamps the envelope's sequence (the gateway wants it increasing;
// the heartbeat goroutine sends too) and writes it.
func (b *rbot) send(env *pb.Envelope) {
	b.wmu.Lock()
	defer b.wmu.Unlock()
	b.wseq++
	env.Seq = b.wseq
	data, _ := proto.Marshal(env)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = b.c.Write(ctx, websocket.MessageBinary, data)
}

// pump handles the envelopes that arrive within d.
func (b *rbot) pump(d time.Duration) {
	tm := time.NewTimer(d)
	defer tm.Stop()
	for {
		select {
		case env, ok := <-b.in:
			if !ok {
				b.t.Fatal("connection closed")
			}
			b.handle(env)
		case <-tm.C:
			return
		}
	}
}

// until handles envelopes until match accepts one.
func (b *rbot) until(d time.Duration, match func(*pb.Envelope) bool) *pb.Envelope {
	b.t.Helper()
	deadline := time.After(d)
	for {
		select {
		case env, ok := <-b.in:
			if !ok {
				b.t.Fatal("connection closed")
			}
			b.handle(env)
			if match(env) {
				return env
			}
		case <-deadline:
			b.t.Fatalf("no expected envelope within %s (errors %v)", d, b.errs)
		}
	}
}

// now is the server clock: the range runs on this machine's system clock.
func now() int64 { return time.Now().UnixMilli() }

func ptOfV(v *pb.Vec2) geom.Pt { return geom.Pt{X: int64(v.GetXMm()), Y: int64(v.GetYMm())} }
func vecOf(p geom.Pt) *pb.Vec2 { return &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)} }

func (b *rbot) handle(env *pb.Envelope) {
	if n := env.GetDisconnectNotice(); n != nil {
		b.t.Fatalf("disconnected: %v", n)
	}
	if e := env.GetError(); e != nil {
		b.errs = append(b.errs, skillErr{at: now(), skill: b.rids[env.GetRequestId()], code: e.GetCode()})
	}
	if s := env.GetWorldSnapshot(); s != nil {
		b.onSnapshot(s)
	}
	if u := env.GetWorldTickUpdate(); u != nil {
		b.onTick(u)
	}
}

func (b *rbot) onSnapshot(s *pb.WorldSnapshot) {
	b.snap = s
	self := s.GetSelf()
	b.me, b.pos, b.moving = self.GetEntityId(), ptOfV(self.GetPosition()), false
	b.speed, b.mp, b.mpMax, b.hp, b.hpMax = self.GetEffectiveMoveSpeedMmS(), self.GetMp(), self.GetMpMax(), self.GetHp(), self.GetHpMax()
	clear(b.ents)
	for _, e := range s.GetVisible() {
		b.ents[e.GetRef().GetEntityId()] = ptOfV(e.GetMove().GetPosition())
	}
}

func (b *rbot) onTick(u *pb.WorldTickUpdate) {
	for _, e := range u.GetEntered() {
		b.ents[e.GetRef().GetEntityId()] = ptOfV(e.GetMove().GetPosition())
		b.hpMaxOf[e.GetRef().GetEntityId()] = e.GetHpMax()
	}
	for _, m := range u.GetMoves() {
		b.ents[m.GetEntityId()] = ptOfV(m.GetPosition())
	}
	if c := u.GetCorrection(); c != nil {
		b.corrections = append(b.corrections, c)
		b.pos, b.moving = ptOfV(c.GetPosition()), false
	}
	for _, ev := range u.GetEvents() {
		b.log = append(b.log, tickEvent{at: u.GetServerTimeUnixMs(), ev: ev})
		b.onEvent(ev)
	}
}

func (b *rbot) onEvent(ev *pb.WorldEvent) {
	switch {
	case ev.GetCooldownSync() != nil:
		for _, c := range ev.GetCooldownSync().GetCooldowns() {
			b.readyAt[c.GetSkillId()] = c.GetReadyAtUnixMs()
		}
	case ev.GetCastStarted() != nil && ev.GetCastStarted().GetCasterEntityId() == b.me:
		b.lastCast = ev.GetCastStarted()
		b.lockedUntil = b.lastCast.GetRecoveryEndUnixMs()
		if d := skillDisplay(b, b.lastCast.GetSkillId()); d != nil && b.lastCast.GetWarning() != nil &&
			(d.GetMovement() == pb.SkillMovement_SKILL_MOVEMENT_DASH || d.GetMovement() == pb.SkillMovement_SKILL_MOVEMENT_DASH_TO_TARGET) {
			// a displacement skill's warning is drawn at its predicted landing (DEC-2026-140②)
			b.dashLand, b.dashAt = ptOfV(b.lastCast.GetWarning().GetOrigin()), b.lastCast.GetCommitAtUnixMs()
		}
	case ev.GetSkillResolved() != nil && ev.GetSkillResolved().GetCasterEntityId() == b.me &&
		ev.GetSkillResolved().GetOutcome() == pb.CastOutcome_CAST_OUTCOME_CANCELLED:
		b.lockedUntil = 0
	case ev.GetResourceSync() != nil && ev.GetResourceSync().GetEntityId() == b.me:
		r := ev.GetResourceSync()
		b.hp, b.hpMax, b.mp, b.mpMax = r.GetHp(), r.GetHpMax(), r.GetMp(), r.GetMpMax()
	case ev.GetDamageDealt() != nil && ev.GetDamageDealt().GetTargetEntityId() == b.me:
		b.hp = ev.GetDamageDealt().GetTargetHpAfter()
	case ev.GetMoveLockSync() != nil:
		b.stunned = slices.ContainsFunc(ev.GetMoveLockSync().GetReasons(), func(r pb.MoveLockReason) bool {
			return r == pb.MoveLockReason_MOVE_LOCK_REASON_HARD_CONTROL || r == pb.MoveLockReason_MOVE_LOCK_REASON_NOT_ALIVE
		})
	case ev.GetAttributesSync() != nil && ev.GetAttributesSync().GetEffectiveMoveSpeedMmS() > 0:
		b.speed = ev.GetAttributesSync().GetEffectiveMoveSpeedMmS()
	}
}

// at is the predicted own position (client-side prediction along the last
// accepted path; corrections reset it).
func (b *rbot) at() geom.Pt {
	if b.dashAt > 0 && now() >= b.dashAt {
		b.pos, b.moving, b.dashAt = b.dashLand, false, 0 // own dash: land where its warning was drawn
	}
	if !b.moving {
		return b.pos
	}
	d := isqrt(geom.Dist2(b.from, b.to))
	gone := b.speed * time.Since(b.moveAt).Milliseconds() / 1000
	if d == 0 || gone >= d {
		b.pos, b.moving = b.to, false
		return b.pos
	}
	b.pos = geom.Pt{X: b.from.X + (b.to.X-b.from.X)*gone/d, Y: b.from.Y + (b.to.Y-b.from.Y)*gone/d}
	return b.pos
}

func (b *rbot) walk(to geom.Pt) {
	from := b.at()
	b.moveSeq++
	b.send(&pb.Envelope{ProtocolVersion: 2, Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: b.moveSeq,
		Mode: &pb.MoveIntent_Path{Path: &pb.MovePath{Waypoints: []*pb.Vec2{vecOf(to)}}}, ReportedPosition: vecOf(from)}}})
	b.from, b.to, b.moveAt, b.moving = from, to, time.Now(), true
}

func (b *rbot) stop() {
	p := b.at()
	b.moveSeq++
	b.send(&pb.Envelope{ProtocolVersion: 2, Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: b.moveSeq,
		ReportedPosition: vecOf(p)}}})
	b.moving = false
}

// cast submits skill on target (ground skills at pos when target is 0).
func (b *rbot) cast(skill string, target uint64, pos *geom.Pt) uint32 {
	b.castSeq++
	b.seq++
	rid := fmt.Sprintf("c%d", b.seq)
	b.rids[rid] = skill
	s := &pb.SkillSubmit{CastSeq: b.castSeq, SkillId: skill, TargetEntityId: target}
	if pos != nil {
		s.TargetPosition = vecOf(*pos)
	}
	if at, ok := b.ents[target]; ok && target != 0 {
		s.Facing = &pb.Direction{AngleMdeg: angleTo(b.at(), at)} // aim like a client: face the target
	}
	b.send(&pb.Envelope{ProtocolVersion: 2, RequestId: rid, Payload: &pb.Envelope_SkillSubmit{SkillSubmit: s}})
	return b.castSeq
}

func (b *rbot) cancelCast(seq uint32) {
	b.send(&pb.Envelope{ProtocolVersion: 2, Payload: &pb.Envelope_SkillCancel{SkillCancel: &pb.SkillCancel{CastSeq: seq}}})
}

// angleTo is the facing from a to b in millidegrees (0 = +x, counter-
// clockwise, as the protocol's Direction).
func angleTo(a, b geom.Pt) uint32 {
	deg := math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X)) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	return uint32(math.Round(deg*1000)) % 360_000
}

// shapeOf is a warning as the hit test reads it.
func shapeOf(w *pb.WarningShape) combat.Shape {
	kind := strings.TrimPrefix(w.GetKind().String(), "SHAPE_KIND_")
	return combat.Shape{Kind: kind, Origin: ptOfV(w.GetOrigin()), Facing: w.GetFacing().GetAngleMdeg(),
		Radius: int64(w.GetRadiusMm()), Length: int64(w.GetLengthMm()), Width: int64(w.GetWidthMm()), AngleMdeg: w.GetAngleMdeg()}
}
