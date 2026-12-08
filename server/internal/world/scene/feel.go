package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// autoCommand handles AutoAttack (DEC-2026-148①, P1-S07); it reports
// whether cmd was one. Turning it on checks the target as a basic attack
// would (range aside) and answers a bad one with the same error code; on
// at another target stops the old one as TARGET_SWITCHED.
func (s *Scene) autoCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetAutoAttack()
	if in == nil {
		return false
	}
	if s.cfg.Skills == nil || e.Kind != entity.Player {
		return true
	}
	if !in.GetOn() {
		s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_CANCELLED)
		return true
	}
	tgt := entity.ID(in.GetTargetEntityId())
	if code := s.cfg.Skills.AutoTarget(s, e, tgt); code != 0 {
		s.reply(t, cmd, e, code)
		return true
	}
	if e.Auto.On && e.Auto.Target != tgt {
		s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_TARGET_SWITCHED)
	}
	e.Auto = entity.AutoAttack{On: true, Target: tgt}
	return true
}

// stopAuto turns e's auto attack off and tells the player why.
func (s *Scene) stopAuto(t zone.Tick, e *entity.Entity, reason pb.AutoAttackStopReason) {
	if !e.Auto.On {
		return
	}
	target := e.Auto.Target
	e.Auto = entity.AutoAttack{}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_AutoAttackStopped{
		AutoAttackStopped: &pb.AutoAttackStopped{TargetEntityId: uint64(target), Reason: reason}}}})
}

// moved is a player's move intent (P1-S07): it stops auto attack and
// releases a basic attack in progress so the move is not refused by the
// cast lock (cast.Machine.Release).
func (s *Scene) moved(t zone.Tick, e *entity.Entity) {
	s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_MOVED)
	s.interruptOn(t, e, travel.OnMove, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_MOVE)
	if s.cfg.Skills == nil {
		return
	}
	if o, ok := s.cfg.Skills.Release(e); ok {
		s.resolved(t, e, o)
	}
}

// hitWeight is a settlement's hit weight (P1-S07): heavy for a critical
// hit or a skill the skill table tags heavy (cast.HeavyTag), light
// otherwise. The client picks its hit reaction from it.
func (s *Scene) hitWeight(d *resolve.Detail) pb.HitWeight {
	if d.Applied.Critical {
		return pb.HitWeight_HIT_WEIGHT_HEAVY
	}
	if s.cfg.Skills != nil {
		if en, ok := s.cfg.Skills.Book().Entry(d.Skill); ok && en.Heavy {
			return pb.HitWeight_HIT_WEIGHT_HEAVY
		}
	}
	return pb.HitWeight_HIT_WEIGHT_LIGHT
}

// autoTargetDied stops the auto attacks of e (it died) and of every player
// whose target e was.
func (s *Scene) autoTargetDied(t zone.Tick, e *entity.Entity) {
	s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_SELF_DEAD)
	for _, p := range s.ents.All() {
		if p.Auto.On && p.Auto.Target == e.ID {
			s.stopAuto(t, p, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_TARGET_DEAD)
		}
	}
}

// nextCast starts player e's next cast when it has none: the buffered
// submission once due, else the auto attack. It reports whether one began.
func (s *Scene) nextCast(t zone.Tick, e *entity.Entity) bool {
	if e.Buffered.Active {
		return s.startBuffered(t, e)
	}
	return s.autoStrike(t, e)
}

// buffer holds a submission refused only for being early (cooldown, attack
// interval or the caster's cast in progress) when it would be ready within
// the input buffer; a newer one replaces it and the older is refused. It
// reports whether the submission was held.
func (s *Scene) buffer(t zone.Tick, e *entity.Entity, req cast.Request, requestID string, code pb.ErrorCode) bool {
	if s.cfg.InputBuffer <= 0 || e.Kind != entity.Player || req.Auto ||
		(code != pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN && code != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED) {
		return false
	}
	at, ok := s.cfg.Skills.ReadyAt(e, req.Skill, t.At)
	if !ok || at-t.At > s.cfg.InputBuffer {
		return false
	}
	if e.Buffered.Active {
		s.replyID(t, e, e.Buffered.RequestID, pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED)
	}
	e.Buffered = entity.BufferedCast{Active: true, Due: at, RequestID: requestID, Seq: req.Seq, Skill: req.Skill,
		Target: req.Target, Point: req.Point, HasPoint: req.HasPoint, Facing: req.Facing, HasFacing: req.HasFacing}
	return true
}

// startBuffered submits e's buffered submission once due; a refusal now is
// answered with the held request ID.
func (s *Scene) startBuffered(t zone.Tick, e *entity.Entity) bool {
	b := e.Buffered
	if t.At < b.Due {
		return false
	}
	e.Buffered = entity.BufferedCast{}
	req := cast.Request{Seq: b.Seq, Skill: b.Skill, Target: b.Target, Point: b.Point, HasPoint: b.HasPoint,
		Facing: b.Facing, HasFacing: b.HasFacing}
	mp := e.Combat.MP
	if code := s.cfg.Skills.Submit(s, e, req, t.At); code != 0 {
		s.replyID(t, e, b.RequestID, code)
		return false
	}
	s.castStarted(t, e, req, mp)
	return true
}

// autoStrike starts e's auto attack basic attack when the attack interval
// allows it. A dead, gone or no longer attackable target stops it; out of
// range only pauses it (no chase: approaching is the client's).
func (s *Scene) autoStrike(t zone.Tick, e *entity.Entity) bool {
	if !e.Auto.On {
		return false
	}
	m := s.cfg.Skills
	switch tgt, ok := s.ents.Get(e.Auto.Target); {
	case !e.Alive:
		s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_SELF_DEAD)
		return false
	case ok && !tgt.Alive:
		s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_TARGET_DEAD)
		return false
	case m.AutoTarget(s, e, e.Auto.Target) != 0:
		s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_TARGET_INVALID)
		return false
	case t.At < e.BasicReady:
		return false
	}
	req := cast.Request{Skill: e.Skills.Basic, Target: e.Auto.Target, Auto: true}
	mp := e.Combat.MP
	if m.Submit(s, e, req, t.At) != 0 {
		return false // out of range, a control lock, a safe zone: try again next tick
	}
	s.castStarted(t, e, req, mp)
	return true
}
