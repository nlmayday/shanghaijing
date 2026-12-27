package scene

import (
	"slices"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Telemetry events of the cast state machine (06_data/03).
const (
	eventCastSubmitted = "combat.skill.cast_submitted"
	eventCastResolved  = "combat.skill.resolved"
	eventCounter       = "combat.counter.performed"
	// counterDodge is the counter_type of leaving a warning in time.
	counterDodge = "DODGE"
)

var _ cast.World = (*Scene)(nil)

// Entity implements cast.World.
func (s *Scene) Entity(id entity.ID) (*entity.Entity, bool) { return s.ents.Get(id) }

// TestRange implements cast.World: the scene is a private test range
// instance (P1-A19).
func (s *Scene) TestRange() bool { return s.cfg.TestRange }

// Stacks implements cast.World: the layers of status on holder applied by
// owner (nil owner: every source) from the effect container.
func (s *Scene) Stacks(owner, holder *entity.Entity, status string) int {
	if holder == nil {
		return 0
	}
	var src entity.ID
	if owner != nil {
		src = owner.ID
	}
	return holder.StacksOf(status, src)
}

// All implements cast.World.
func (s *Scene) All() []*entity.Entity { return s.ents.All() }

var _ cast.Ground = (*Scene)(nil)

// SegmentBlocked implements cast.Ground: the map's edge table.
func (s *Scene) SegmentBlocked(a, b geom.Pt) bool { return s.terrain.SegmentBlocked(a, b) }

// safeZones is the map's safe zone query (mapdata.Map implements it).
type safeZones interface{ InSafeZone(geom.Pt) bool }

// InSafeZone implements cast.World: the map's safe zones, boundary
// included; a terrain without safe zones has none.
func (s *Scene) InSafeZone(p geom.Pt) bool {
	z, ok := s.terrain.(safeZones)
	return ok && z.InSafeZone(p)
}

// sightLines is the map's line-of-sight query (mapdata.Map implements it).
type sightLines interface{ SightBlocked(a, b geom.Pt) bool }

// SightBlocked implements cast.World: the map's blocker edges cut a→b;
// a terrain without blockers hides nothing. Units never block.
func (s *Scene) SightBlocked(a, b geom.Pt) bool {
	z, ok := s.terrain.(sightLines)
	return ok && z.SightBlocked(a, b)
}

// SetLoadout gives player e its loadout (join, tests) and builds its skill
// view without telling the client (the snapshot carries it).
func (s *Scene) SetLoadout(e *entity.Entity, lo entity.Loadout) {
	e.Skills = lo
	e.SkillView = s.skillView(e)
	s.syncPassives(zone.Tick{Seq: s.tick, At: s.at}, e)
}

// UnlockSkills opens a GM debug unlock for e (gm UnlockSkills,
// DEC-2026-106①) and returns the skills e may now equip.
func (s *Scene) UnlockSkills(t zone.Tick, e *entity.Entity, gm port.GMCaller, all bool, ids []build.SkillID) []build.SkillID {
	if s.cfg.Skills == nil {
		return nil
	}
	s.cfg.Skills.OpenDebug(e, gm.SessionID, all, ids)
	s.skillsChanged(t, e)
	return s.cfg.Skills.UnlockedSkills(s, e)
}

// Equip sets e's active bar (0 or the error code).
func (s *Scene) Equip(t zone.Tick, e *entity.Entity, bar []build.SkillID) pb.ErrorCode {
	if s.cfg.Skills == nil {
		return pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	code := s.cfg.Skills.Equip(s, e, bar)
	if code == 0 {
		s.skillsChanged(t, e)
	}
	return code
}

// SwitchManual is the GM debug manual switch (gm SwitchManual).
func (s *Scene) SwitchManual(t zone.Tick, e *entity.Entity, gm port.GMCaller, manual build.ManualID) pb.ErrorCode {
	if s.cfg.Skills == nil {
		return pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	code := s.cfg.Skills.SwitchManual(s, e, gm.SessionID, manual)
	if code == 0 {
		s.skillsChanged(t, e)
	}
	return code
}

// SetNode changes e's realm node (breakthrough unlocks skills).
func (s *Scene) SetNode(t zone.Tick, e *entity.Entity, node build.Node) {
	e.Skills.Node = node
	s.skillsChanged(t, e)
}

// EndGMSession closes every debug unlock the GM session opened in this
// map; the persistent manual and bar apply again at once.
func (s *Scene) EndGMSession(t zone.Tick, session string) {
	s.begin(t)
	s.endGMState(t, session)
	if s.cfg.Skills == nil {
		return
	}
	for _, e := range s.ents.All() {
		if s.cfg.Skills.CloseDebug(e, session) {
			s.skillsChanged(t, e)
		}
	}
}

// Interrupt applies an interrupt event of power to e's cast (the control
// pipeline calls it, P2-A02). Super armour does not stop it (05 §7.0: 霸体
// 不自动免疫打断; only the skill's interrupt_immune does, in combat.Interrupt).
func (s *Scene) Interrupt(t zone.Tick, e *entity.Entity, power int) error {
	_, _, err := s.interrupt(t, e, power)
	return err
}

// interrupt is Interrupt reporting whether it ended e's cast and whether
// that cast was heavy (CastStarted.heavy; ISS-337② key mechanic).
func (s *Scene) interrupt(t zone.Tick, e *entity.Entity, power int) (ended, heavy bool, err error) {
	if s.cfg.Skills == nil {
		return false, false, nil
	}
	o, err := s.cfg.Skills.Interrupt(e, power, t.At)
	if err != nil || !o.End {
		return false, false, err
	}
	heavy = o.Cast.Heavy
	s.cooldownSync(t, e, o.Cast.Skill)
	s.resolved(t, e, o)
	return true, heavy, nil
}

// skillView is e's current skill bar view; nil without the machine.
func (s *Scene) skillView(e *entity.Entity) *pb.SelfSkillsChanged {
	m := s.cfg.Skills
	if m == nil || e.Kind != entity.Player {
		return nil
	}
	v := &pb.SelfSkillsChanged{Skills: m.Displays(s, e), BasicAttackSkillId: string(e.Skills.Basic), ManualId: string(m.Manual(e))}
	for _, id := range m.Bar(e) {
		v.EquippedSkillIds = append(v.EquippedSkillIds, string(id))
	}
	for _, id := range m.UnlockedSkills(s, e) {
		v.UnlockedSkillIds = append(v.UnlockedSkillIds, string(id))
	}
	v.ManualSwitch = s.manualSwitch(e)
	// 功法页 (P2-A09b): the book's shared lists, built once at load.
	v.Manuals, v.SlotUnlockNodes = m.Book().Manuals(e.Skills.Class), m.Book().SlotUnlockNodes()
	return v
}

// skillsChanged rebuilds e's view and, when it differs, sends it to the
// player (DEC-2026-131).
func (s *Scene) skillsChanged(t zone.Tick, e *entity.Entity) {
	s.syncPassives(t, e)
	v := s.skillView(e)
	if v == nil || sameView(v, e.SkillView) {
		return
	}
	e.SkillView = v
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SelfSkillsChanged{SelfSkillsChanged: v}}})
}

func sameView(a, b *pb.SelfSkillsChanged) bool {
	if b == nil || len(a.Skills) != len(b.Skills) {
		return false
	}
	for i := range a.Skills {
		// Displays carrying a damage range are per-player copies: compare
		// by value (a shared display compares equal to itself at once).
		if a.Skills[i] != b.Skills[i] && !proto.Equal(a.Skills[i], b.Skills[i]) {
			return false
		}
	}
	return a.ManualId == b.ManualId && a.BasicAttackSkillId == b.BasicAttackSkillId &&
		slices.Equal(a.EquippedSkillIds, b.EquippedSkillIds) && slices.Equal(a.UnlockedSkillIds, b.UnlockedSkillIds) &&
		proto.Equal(a.ManualSwitch, b.ManualSwitch)
}

// skillCommand handles SkillSubmit and SkillCancel; it reports whether
// cmd was one.
func (s *Scene) skillCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	switch p := cmd.Envelope.GetPayload().(type) {
	case *pb.Envelope_SkillSubmit:
		if s.cfg.Skills != nil {
			s.submit(t, cmd, e, p.SkillSubmit)
		}
	case *pb.Envelope_SkillCancel:
		if s.cfg.Skills != nil {
			s.cancel(t, cmd, e, p.SkillCancel.GetCastSeq())
		}
	default:
		return false
	}
	return true
}

func (s *Scene) submit(t zone.Tick, cmd *port.Command, e *entity.Entity, in *pb.SkillSubmit) {
	req := cast.Request{Seq: in.GetCastSeq(), Skill: build.SkillID(in.GetSkillId()), Target: entity.ID(in.GetTargetEntityId())}
	if p := in.GetTargetPosition(); p != nil {
		req.Point, req.HasPoint = geom.Pt{X: int64(p.GetXMm()), Y: int64(p.GetYMm())}, true
	}
	if f := in.GetFacing(); f != nil {
		req.Facing, req.HasFacing = f.GetAngleMdeg(), true
	}
	s.trySubmit(t, e, req, cmd.Envelope.GetRequestId())
}

// trySubmit runs a player's submission: started, held by the input buffer
// (P1-S07) or refused with an ErrorReply carrying requestID.
func (s *Scene) trySubmit(t zone.Tick, e *entity.Entity, req cast.Request, requestID string) bool {
	mp := e.Combat.MP
	if code := s.cfg.Skills.Submit(s, e, req, t.At); code != 0 {
		if !s.buffer(t, e, req, requestID, code) {
			s.replyID(t, e, requestID, code)
		}
		return false
	}
	s.castStarted(t, e, req, mp)
	return true
}

// castStarted announces a cast the machine just started: the combat
// state, combat.skill.cast_submitted, CastStarted to the caster (with its
// cast_seq) and its onlookers, and a player's basic attack interval as the
// basic attack's cooldown (P1-S07). A basic attack whose recovery the cast
// cut short resolves first. A buffered submission still waiting is
// refused: this cast took its place.
func (s *Scene) castStarted(t zone.Tick, e *entity.Entity, req cast.Request, mp int64) {
	if o, ok := s.cfg.Skills.TakeCut(); ok {
		s.resolved(t, e, o) // the basic attack's recovery this cast cut short (DEC-2026-150)
	}
	s.engaged(t, e)
	s.channelOnCast(t, e)
	s.emitTelemetry(t, e, eventCastSubmitted,
		telemetry.String("skill_id", string(req.Skill)), telemetry.Int("cast_seq", int64(e.Cast.Seq)),
		telemetry.Int("resource_before", mp), telemetry.String("target_type", e.Cast.Contract.TargetRule))
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: wsync.CastStarted(e, t.At, true)}}})
	s.Emit(t, wsync.Event{Subject: e.ID, Others: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: wsync.CastStarted(e, t.At, false)}}})
	if e.Cast.Basic && e.Kind == entity.Player {
		s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CooldownSync{CooldownSync: &pb.CooldownSync{
			Cooldowns: []*pb.CooldownEntry{{SkillId: string(e.Cast.Skill), ReadyAtUnixMs: int64(e.BasicReady), TotalMs: uint32(e.BasicReady - t.At)}}}}}})
	}
	if e.Cast.Stage2 {
		s.recastClosed(t, e, string(e.Cast.Skill)) // the second stage ends the window (P2-F04)
	}
	if e.Buffered.Active {
		s.replyID(t, e, e.Buffered.RequestID, pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED)
		e.Buffered = entity.BufferedCast{}
	}
}

func (s *Scene) cancel(t zone.Tick, cmd *port.Command, e *entity.Entity, seq uint32) {
	o, code := s.cfg.Skills.Cancel(e, seq, t.At)
	if code != 0 {
		s.reply(t, cmd, e, code)
		return
	}
	s.resolved(t, e, o)
}

// reply answers a refused command with an ErrorReply carrying its
// request ID (the player-facing text is the client's).
func (s *Scene) reply(t zone.Tick, cmd *port.Command, e *entity.Entity, code pb.ErrorCode) {
	s.replyID(t, e, cmd.Envelope.GetRequestId(), code)
}

// replyID sends the player an ErrorReply carrying requestID.
func (s *Scene) replyID(t zone.Tick, e *entity.Entity, requestID string, code pb.ErrorCode) {
	if s.cfg.Downlink == nil || e.Conn == "" {
		return
	}
	_ = s.cfg.Downlink.Send(e.Conn, port.Outbound{Envelope: &pb.Envelope{RequestId: requestID, ServerTick: t.Seq,
		Payload: &pb.Envelope_Error{Error: &pb.ErrorReply{Code: code}}}})
}

// timeline steps every cast to the tick's time in entity order: the
// commit point spends and starts the cooldown, the end resolves; a caster
// no longer alive aborts its cast. A player left without a cast then
// starts its buffered submission or its auto attack (P1-S07), stepped at
// once like a cast submitted this tick. The displacements committing this
// tick are settled together first, so their landings do not depend on the
// entity order (ISS-177).
func (s *Scene) timeline(t zone.Tick) {
	if s.cfg.Skills == nil {
		return
	}
	s.expireRecasts(t)
	s.cfg.Skills.PlanDashes(s, t.At)
	for _, e := range s.ents.All() {
		if e.Cast.Active {
			s.stepCast(t, e)
		}
		if e.Kind == entity.Player && !e.Cast.Active && s.nextCast(t, e) && e.Cast.Active {
			s.stepCast(t, e)
		}
	}
	s.flights(t)
}

func (s *Scene) stepCast(t zone.Tick, e *entity.Entity) {
	m := s.cfg.Skills
	if !e.Alive {
		if o, ok := m.Abort(e); ok {
			s.resolved(t, e, o)
		}
		return
	}
	o := m.Step(s, e, t.At)
	if o.Commit && !o.Cast.Basic && !s.recastOnCommit(t, e, &o.Cast, o.RecastOpened) {
		s.cooldownSync(t, e, o.Cast.Skill)
	}
	if o.Commit && s.commitCast(t, e, &o.Cast) {
		s.failCast(e, &o)
	}
	if o.Commit && e.Kind == entity.Monster {
		s.affixOnCommit(t, e, &o.Cast)
	}
	s.dodges(t, e, &o)
	if o.End {
		s.resolved(t, e, o)
	}
}

// resolved announces the end of a cast to the caster (with its cast_seq)
// and its onlookers, and records combat.skill.resolved.
func (s *Scene) resolved(t zone.Tick, e *entity.Entity, o cast.Outcome) {
	c := &o.Cast
	var hits []uint64
	for _, id := range c.Hits {
		hits = append(hits, uint64(id))
	}
	msg := func(seq uint32) *pb.WorldEvent {
		return &pb.WorldEvent{Event: &pb.WorldEvent_SkillResolved{SkillResolved: &pb.SkillResolved{RootEventId: c.Root,
			CasterEntityId: uint64(e.ID), SkillId: string(c.Skill), CastSeq: seq, Outcome: o.Result, InterruptReason: o.Reason,
			HitEntityIds: hits}}}
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: msg(c.Seq)})
	s.Emit(t, wsync.Event{Subject: e.ID, Others: true, Msg: msg(0)})
	s.emitTelemetryMarked(t, e, c.TestMarked, eventCastResolved,
		telemetry.String("skill_id", string(c.Skill)), telemetry.Int("cast_seq", int64(c.Seq)), telemetry.Int("hit_count", int64(len(c.Hits))),
		telemetry.Bool("effective", o.Result == pb.CastOutcome_CAST_OUTCOME_COMMITTED), telemetry.String("interrupt_reason", o.Reason))
	s.event(t, api.Event{Name: eventCastResolved, Subject: api.EntityID(e.ID), Ref: api.SettleRef{Skill: c.Skill}})
	s.castEnded(t, e, &o)
}

// dodges records each target that left the warning before the commit
// point as a successful counter (combat.counter.performed, server part).
// A player who dodged a heavy cast also dodged a heavy hit (P2-S07e,
// ISS-329): the mechanic fact for its quest objectives and the panel
// action for a tutorial step waiting for it. Only a monster's heavy hit
// counts (ISS-369④, 总指挥 2026-12-28): dodging another player's heavy
// skill is still a counter but no quest or tutorial dodge.
func (s *Scene) dodges(t zone.Tick, caster *entity.Entity, o *cast.Outcome) {
	mechanic := o.Cast.Heavy && caster.Kind == entity.Monster
	for _, id := range o.Dodged {
		d, ok := s.ents.Get(id)
		if !ok {
			continue
		}
		s.emitTelemetryMarked(t, d, o.Cast.TestMarked, eventCounter,
			telemetry.Int("telegraph_root_id", int64(o.Cast.Root)), telemetry.String("counter_type", counterDodge),
			telemetry.Bool("success", true), telemetry.Int("entity_id", int64(id)))
		if mechanic && d.Kind == entity.Player {
			s.questFact(d, QuestFact{Kind: port.QuestMechanic, Ref: port.MechanicHeavyHitDodged, Map: s.cfg.MapID,
				At: t.At, Root: o.Cast.Root})
			s.tutorialAction(d, port.TutorialActionHeavyDodge)
		}
	}
}

// cooldownSync tells the player its new cooldown of skill.
func (s *Scene) cooldownSync(t zone.Tick, e *entity.Entity, id build.SkillID) {
	if e.Kind != entity.Player {
		return
	}
	cd, ok := e.Combat.CooldownOf(string(id))
	if !ok {
		return
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CooldownSync{CooldownSync: &pb.CooldownSync{
		Cooldowns: []*pb.CooldownEntry{{SkillId: cd.Skill, ReadyAtUnixMs: int64(cd.ReadyAt), TotalMs: uint32(cd.Total)}}}}}})
}

func (s *Scene) emitTelemetry(t zone.Tick, e *entity.Entity, name string, fields ...telemetry.Field) {
	s.emitTelemetryMarked(t, e, e.Cast.TestMarked, name, fields...)
}

func (s *Scene) emitTelemetryMarked(t zone.Tick, e *entity.Entity, marked bool, name string, fields ...telemetry.Field) {
	_ = s.cfg.Telemetry.Emit(telemetry.Event{Name: name, Class: telemetry.ClassTelemetry, OccurredUnixMs: int64(t.At),
		ServerTick: t.Seq, Character: int64(e.Character),
		TestMarked: marked || s.cfg.TestRange || e.Profile.TestAccount, Fields: fields})
}

// lockSync tells each player its move locks when they changed since the
// last time (DEC-2026-120①); the snapshot carries the current set.
func (s *Scene) lockSync(t zone.Tick) {
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player {
			continue
		}
		l := e.MoveLocks()
		if l == e.SentLocks {
			continue
		}
		e.SentLocks = l
		s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_MoveLockSync{
			MoveLockSync: &pb.MoveLockSync{Reasons: wsync.LockReasons(l)}}}})
	}
}
