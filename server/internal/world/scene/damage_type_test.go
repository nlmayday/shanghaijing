package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// Every settlement carries a damage type (damage-type colours are the same
// game-wide, 04_ux/01): direct hits, area ticks, damage over time. A tick
// carries its skill's configured type; one without a skill type is DIRECT
// (C16 step 17: the poison field's ticks arrived with an empty type).
func TestEveryDamageDealtHasADamageType(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	r.dummy.Template = "m205" // e02_m205's monster_owner: landing hit + area ticks on the player
	if code := r.sc.Cast(r.dummy, "e02_m205", r.pl.ID); code != 0 {
		t.Fatalf("cast e02_m205: %v", code)
	}
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(r.dummy.Move.Pos(), 1000)})
	r.apply(t, r.pl, r.dummy, "t_dot") // a DOT applied outside a cast: no skill
	var sent []*pb.DamageDealt
	for range 160 {
		r.tick()
		sent = append(sent, damageEvents(r.fr.take())...)
	}
	kinds := map[string]int{}
	for _, d := range *log {
		kinds[kindOf(d)]++
		if d.DamageType == "" {
			t.Errorf("%s settlement on %d skill %q: empty damage type", kindOf(d), d.Target, d.Skill)
		}
	}
	for _, d := range sent {
		if d.GetDamageType() == "" {
			t.Errorf("DamageDealt skill %q → %d: empty damage_type", d.GetSkillId(), d.GetTargetEntityId())
		}
		if d.GetSkillId() == "e02_m205" && d.GetDamageType() != "PERSISTENT" {
			t.Errorf("e02_m205 hit typed %q, want its skill's PERSISTENT", d.GetDamageType())
		}
	}
	if kinds["direct"] == 0 || kinds["tick"] < 3 || len(sent) == 0 {
		t.Fatalf("settlements %v, %d sent: the rig did not cover direct hits and ticks", kinds, len(sent))
	}
}

func kindOf(d resolve.Detail) string {
	if d.Periodic {
		return "tick"
	}
	return "direct"
}
