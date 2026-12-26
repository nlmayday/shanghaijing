package scene

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The control pipeline (P2-A02; 02_requirements/05 §7.0, §7.0.1, §7.1,
// §10.2). A control status (hard control, root, knockback, behaviour
// limit) from any effect path lands here:
//
//  1. combat.ApplyControlTo on the target's DR state (entity.Control.DR):
//     duration = base × (1 − tenacity) × DR step, floored, at least the
//     configured minimum; super armour blocks hard control and knockback;
//     knockback once per window, outside the DR.
//  2. The interrupt check runs whether or not the control landed (§7.0:
//     打断与控制分别结算; super armour does not stop it, DR immunity and
//     the knockback window do, ISS-324① 总指挥 2026-12-25): a
//     status with interrupt_power > 0 breaks an interruptible windup
//     (Scene.Interrupt) and, by its interrupts_channel, a channel.
//  3. A landed duration control is a container instance with the computed
//     expiry; the action locks follow the container (controlLocks). A
//     landed knockback moves the target at once (knockback).

// applyControl lands control status sd of effects row effect from src on
// tgt; inst is the container instance with base duration base.
func (s *Scene) applyControl(t zone.Tick, src, tgt *entity.Entity, sd combat.StatusDef, inst entity.Effect, base num.Millis, marked bool) error {
	ten, _ := tgt.Stats.Get(attr.StatTenacity)
	in := combat.ControlInput{StatusID: sd.ID, Base: base, Tenacity: num.BPS(ten), At: t.At, SuperArmor: s.HasTag(tgt, tagSuperArmor)}
	r, err := combat.ApplyControlTo(s.statusParams(), in, &tgt.Combat.CC.DR)
	if err != nil {
		return fmt.Errorf("scene: control %s: %w", sd.ID, err)
	}
	if r.InterruptPower > 0 {
		broke, heavy, err := s.interrupt(t, tgt, r.InterruptPower)
		if err != nil {
			return err
		}
		if broke {
			s.lootOnMechanic(t, src, tgt, heavy)
		}
	}
	s.channelOnStatus(t, tgt, sd.ID)
	switch {
	case !r.Applied:
		s.emitResisted(t, src, tgt, sd, r.Reason)
		return nil
	case sd.Category == combat.CategoryKnockback:
		s.knockback(t, src, tgt, int64(r.Distance))
		s.emitApplied(t, src, tgt, inst.Effect, inst.Status, 0, 0, 1, marked)
		return nil
	}
	inst.ExpiresAt = t.At + r.Duration
	before, after, err := s.addInstance(tgt, inst)
	if err != nil {
		return err
	}
	s.emitApplied(t, src, tgt, inst.Effect, inst.Status, r.Duration, before, after, marked)
	return nil
}

// emitResisted tells tgt and its viewers that control sd from src was
// resisted for reason (P2-S07j ControlResisted): one event per resisted
// application, nothing for a control that landed or one without a reason.
func (s *Scene) emitResisted(t zone.Tick, src, tgt *entity.Entity, sd combat.StatusDef, reason string) {
	why := resistReasonOf(reason)
	if why == pb.ControlResistReason_CONTROL_RESIST_REASON_UNSPECIFIED {
		return
	}
	s.Emit(t, wsync.Event{Subject: tgt.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_ControlResisted{ControlResisted: &pb.ControlResisted{
		TargetEntityId: uint64(tgt.ID), SourceEntityId: uint64(src.ID), StatusId: sd.ID, Category: categoryOf(sd.Category), Reason: why}}}})
}

// resistReasonOf maps a combat.ApplyControl reason to the wire reason.
func resistReasonOf(reason string) pb.ControlResistReason {
	switch reason {
	case combat.ReasonSuperArmor:
		return pb.ControlResistReason_CONTROL_RESIST_REASON_SUPER_ARMOR
	case combat.ReasonDRImmune:
		return pb.ControlResistReason_CONTROL_RESIST_REASON_DR_IMMUNE
	case combat.ReasonKnockbackWindow:
		return pb.ControlResistReason_CONTROL_RESIST_REASON_KNOCKBACK_WINDOW
	}
	return pb.ControlResistReason_CONTROL_RESIST_REASON_UNSPECIFIED
}

// knockback pushes tgt dist away from src (05 §7.0.1 KNOCKBACK) through
// the P1 displacement check (combat.Land, SEC-003 as DEC-2026-141②
// restates it): never through terrain, a wall stops it at the last
// standable point before it. A knocked player is told with a
// DISPLACEMENT correction. P2-A06's context capability calls this too.
func (s *Scene) knockback(t zone.Tick, src, tgt *entity.Entity, dist int64) {
	from := tgt.Move.Pos()
	to := combat.Land(s, from, combat.KnockbackGoal(src.Move.Pos(), from, src.Move.Facing(), dist))
	if to == from {
		return
	}
	s.Place(tgt, to)
	if tgt.Kind == entity.Player {
		s.gmCorr = append(s.gmCorr, wsync.Correction{Entity: tgt.ID, Msg: &pb.PositionCorrection{
			Position: &pb.Vec2{XMm: int32(to.X), YMm: int32(to.Y)}, Facing: &pb.Direction{AngleMdeg: tgt.Move.Facing()},
			Reason: pb.CorrectionReason_CORRECTION_REASON_DISPLACEMENT, LastAcceptedSeq: tgt.Move.LastAccepted(), ServerTick: t.Seq}})
	}
}

// controlLocks derives e's action locks from its container (called on
// every container change).
func (s *Scene) controlLocks(e *entity.Entity) {
	cc := &e.Combat.CC
	cc.Hard, cc.Root, cc.Silence, cc.Disarm = false, false, false, false
	for i := range e.Combat.Effects {
		st := e.Combat.Effects[i].Status
		if st == "" {
			continue
		}
		d, ok := s.statusDef(st)
		if !ok {
			continue
		}
		switch d.Category {
		case combat.CategoryHardCC:
			cc.Hard = true
		case combat.CategoryRoot:
			cc.Root = true
		case combat.CategoryBehaviorLimit:
			cc.Silence = cc.Silence || d.DRGroup == drSilence
			cc.Disarm = cc.Disarm || d.DRGroup == drDisarm
		}
	}
}

// DR groups of the behaviour limits (status.dr_group, combat_rules.control_dr).
const (
	drSilence = "SILENCE"
	drDisarm  = "DISARM"
)
