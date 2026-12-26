package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Ally-target skills cast through the scene (ISS-352, 总指挥 2026-12-26):
// ALLY takes a friendly other entity, ALLY_OR_SELF a friendly one or the
// caster itself (target 0 = self); the skill's effects land on the
// resolved target, not on the caster.

// allyRig is healRig with the caster on loadout (class, manual, node 5)
// and its bar; the peer player stands 5 m away, the dummy 2 m.
func allyRig(t *testing.T, class, manual string, bar ...build.SkillID) *castRig {
	t.Helper()
	r, _ := healRig(t, nil)
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: build.ClassID(class), Manual: build.ManualID(manual), Node: 5, Basic: build.SkillID(class + "_a0"), Bar: bar})
	r.tick()
	r.fr.take()
	return r
}

// castTo submits skill at target and runs the loop past its commit point;
// it returns the error code the caster was answered with (0: none).
func (r *castRig) castTo(skill string, target entity.ID) pb.ErrorCode {
	r.tick(r.submit(skill, target))
	code := pb.ErrorCode(0)
	for _, env := range r.fr.take() {
		if e := env.GetError(); e != nil {
			code = e.Code
		}
	}
	for range 12 { // every ally skill commits within 400 ms
		r.tick()
	}
	return code
}

func hasEffectRow(e *entity.Entity, id string) bool {
	for _, x := range e.Combat.Effects {
		if x.Effect == id {
			return true
		}
	}
	return false
}

func TestAllyCastZYWJ2OnAlly(t *testing.T) {
	r := allyRig(t, "zyw", "zyw_jin", "zyw_j2")
	if code := r.castTo("zyw_j2", r.peer.ID); code != 0 {
		t.Fatalf("zyw_j2 on an ally refused: %v", code)
	}
	if !hasEffectRow(r.peer, "zyw_j2_share") {
		t.Fatalf("ally has no zyw_j2_share: %+v", r.peer.Combat.Effects)
	}
	if hasEffectRow(r.pl, "zyw_j2_share") {
		t.Errorf("caster got its own ally buff: %+v", r.pl.Combat.Effects)
	}
}

func TestAllyCastZYWJ2OnSelfRejected(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target func(r *castRig) entity.ID
	}{
		{"self", func(r *castRig) entity.ID { return r.pl.ID }},
		{"target 0", func(*castRig) entity.ID { return 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := allyRig(t, "zyw", "zyw_jin", "zyw_j2")
			if code := r.castTo("zyw_j2", tc.target(r)); code != pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET {
				t.Fatalf("ALLY skill on self answered %v, want SKILL_INVALID_TARGET", code)
			}
			if hasEffectRow(r.pl, "zyw_j2_share") || r.pl.Cast.Active {
				t.Error("refused cast changed the caster")
			}
		})
	}
}

func TestAllyCastRejectsEnemy(t *testing.T) {
	for _, tc := range []struct{ class, manual, skill string }{
		{"zyw", "zyw_jin", "zyw_j2"},
		{"bcd", "bcd_hui", "bcd_a2"},
		{"bcd", "bcd_hui", "bcd_h2"},
	} {
		t.Run(tc.skill, func(t *testing.T) {
			r := allyRig(t, tc.class, tc.manual, build.SkillID(tc.skill))
			if code := r.castTo(tc.skill, r.dummy.ID); code != pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET {
				t.Fatalf("%s on an enemy answered %v, want SKILL_INVALID_TARGET", tc.skill, code)
			}
		})
	}
}

// allyOrSelfTargets are the ways to aim an ALLY_OR_SELF skill: the
// returned holder must get the effect.
var allyOrSelfTargets = []struct {
	name string
	aim  func(r *castRig) (target entity.ID, holder *entity.Entity)
}{
	{"ally", func(r *castRig) (entity.ID, *entity.Entity) { return r.peer.ID, r.peer }},
	{"self", func(r *castRig) (entity.ID, *entity.Entity) { return r.pl.ID, r.pl }},
	{"target 0", func(r *castRig) (entity.ID, *entity.Entity) { return 0, r.pl }},
}

func TestAllyCastBCDA2Heals(t *testing.T) {
	for _, tc := range allyOrSelfTargets {
		t.Run(tc.name, func(t *testing.T) {
			r := allyRig(t, "bcd", "bcd_hui", "bcd_a2", "bcd_h2")
			r.peer.Combat.HP = 1000
			r.pl.Combat.HP = 1000
			target, holder := tc.aim(r)
			other := r.peer
			if holder == r.peer {
				other = r.pl
			}
			if code := r.castTo("bcd_a2", target); code != 0 {
				t.Fatalf("bcd_a2 refused: %v", code)
			}
			if holder.Combat.HP <= 1000 {
				t.Fatalf("target not healed: HP %d", holder.Combat.HP)
			}
			if other.Combat.HP != 1000 {
				t.Errorf("heal landed on the wrong entity: HP %d", other.Combat.HP)
			}
		})
	}
}

func TestAllyCastBCDH2Shields(t *testing.T) {
	for _, tc := range allyOrSelfTargets {
		t.Run(tc.name, func(t *testing.T) {
			r := allyRig(t, "bcd", "bcd_hui", "bcd_a2", "bcd_h2")
			target, holder := tc.aim(r)
			other := r.peer
			if holder == r.peer {
				other = r.pl
			}
			if code := r.castTo("bcd_h2", target); code != 0 {
				t.Fatalf("bcd_h2 refused: %v", code)
			}
			if len(holder.Combat.Shields) == 0 || !hasEffectRow(holder, "bcd_h2_heal_received") {
				t.Fatalf("target has no shield or heal-received buff: shields %+v effects %+v", holder.Combat.Shields, holder.Combat.Effects)
			}
			if len(other.Combat.Shields) != 0 || hasEffectRow(other, "bcd_h2_heal_received") {
				t.Errorf("bcd_h2 also landed on the other player")
			}
		})
	}
}
