package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-S07j 控制被抵抗事件（02_requirements/05 §7.1）: a control that super
// armour, DR immunity or the knockback window resisted is one
// ControlResisted to the target and its viewers; a landed control sends
// none. In ccRig the controlled player pl is c9 and peer (c8) sees it.

// applyInTick lands effect inside a new tick, before its phases run, as
// the effects phase does, so the tick's downlink carries what it emitted.
func (r *castRig) applyInTick(t *testing.T, src, tgt *entity.Entity, effect string) {
	t.Helper()
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	if err := r.sc.ApplyEffect(tk, src, tgt, effect); err != nil {
		t.Fatalf("apply %s: %v", effect, err)
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

// resistedSeen is what connection c received of ControlResisted on target
// since the last take.
func resistedSeen(r *castRig, c port.ConnID, target entity.ID) []*pb.ControlResisted {
	var out []*pb.ControlResisted
	for i, env := range r.fr.list {
		if r.fr.conns[i] != c {
			continue
		}
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if x := ev.GetControlResisted(); x != nil && x.GetTargetEntityId() == uint64(target) {
				out = append(out, x)
			}
		}
	}
	return out
}

// wantResisted checks that the target and its viewer each got exactly one
// ControlResisted with the given fields.
func wantResisted(t *testing.T, r *castRig, src entity.ID, status string, cat pb.StatusCategory, reason pb.ControlResistReason) {
	t.Helper()
	for _, c := range []port.ConnID{"c9", "c8"} {
		got := resistedSeen(r, c, r.pl.ID)
		if len(got) != 1 {
			t.Fatalf("%s: %d ControlResisted, want 1: %v", c, len(got), got)
		}
		x := got[0]
		if x.GetSourceEntityId() != uint64(src) || x.GetStatusId() != status || x.GetCategory() != cat || x.GetReason() != reason {
			t.Fatalf("%s: %v, want source %d status %s category %v reason %v", c, x, src, status, cat, reason)
		}
	}
}

// Super armour resists a stun: exactly one ControlResisted SUPER_ARMOR
// (HARD_CC, stun, source the dummy) to the target and its viewer.
func TestControlResistedSuperArmor(t *testing.T) {
	r := ccRig(t, flat{})
	r.apply(t, r.pl, r.pl, "t_sa")
	r.tick()
	r.fr.take()
	r.applyInTick(t, r.dummy, r.pl, "t_stun")
	wantResisted(t, r, r.dummy.ID, "stun", pb.StatusCategory_STATUS_CATEGORY_HARD_CC, pb.ControlResistReason_CONTROL_RESIST_REASON_SUPER_ARMOR)
}

// The fourth hard control in a sequence hits DR immunity: DR_IMMUNE.
func TestControlResistedDRImmune(t *testing.T) {
	r := ccRig(t, flat{})
	for i := 0; i < 3; i++ {
		r.apply(t, r.dummy, r.pl, "t_stun")
		r.untilGone(t, r.pl, "stun")
	}
	r.tick()
	r.fr.take()
	r.applyInTick(t, r.dummy, r.pl, "t_stun")
	wantResisted(t, r, r.dummy.ID, "stun", pb.StatusCategory_STATUS_CATEGORY_HARD_CC, pb.ControlResistReason_CONTROL_RESIST_REASON_DR_IMMUNE)
}

// A second knockback inside the window: KNOCKBACK_WINDOW.
func TestControlResistedKnockbackWindow(t *testing.T) {
	r := ccRig(t, flat{})
	r.sc.Place(r.dummy, geom.Pt{X: start - 1000, Y: start})
	r.apply(t, r.dummy, r.pl, "t_knock")
	r.tick()
	r.fr.take()
	r.applyInTick(t, r.dummy, r.pl, "t_knock")
	wantResisted(t, r, r.dummy.ID, "knockback", pb.StatusCategory_STATUS_CATEGORY_KNOCKBACK, pb.ControlResistReason_CONTROL_RESIST_REASON_KNOCKBACK_WINDOW)
}

// Landed controls (stun, root, the first knockback) and a status under super
// armour (a slow, not resisted) send no ControlResisted.
func TestControlLandedSendsNoResisted(t *testing.T) {
	r := ccRig(t, flat{})
	r.sc.Place(r.dummy, geom.Pt{X: start - 1000, Y: start})
	r.applyInTick(t, r.dummy, r.pl, "t_stun")
	r.applyInTick(t, r.dummy, r.pl, "t_root")
	r.applyInTick(t, r.dummy, r.pl, "t_knock")
	r.applyInTick(t, r.pl, r.pl, "t_sa")
	r.applyInTick(t, r.dummy, r.pl, "t_slow")
	for _, c := range []port.ConnID{"c9", "c8"} {
		if got := resistedSeen(r, c, r.pl.ID); len(got) != 0 {
			t.Fatalf("%s: landed controls sent ControlResisted %v", c, got)
		}
	}
}
