package scene_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// A behaviour names single-hit modifiers by effects row and use only
// (DEC-2026-140①): the kernel reads each row's coefficient_fp, settles
// with them and records each as a step of the detail; the cast tells the
// behaviour how many targets the geometry selected. An unknown row or use
// settles nothing.
func TestContextHitMods(t *testing.T) {
	var selected []int
	var reps []api.DamageReport
	var errs []error
	mods := []api.HitMod{{Effect: "qmj_a3_single_target", Use: api.ModFactor}, {Effect: "qmj_s1_flaw_burst", Use: api.ModDamageBonus}}
	var calls []string
	pr := probe{name: "p", calls: &calls, hit: func(ctx api.Context, c api.Cast, tgt api.EntityID) error {
		selected = append(selected, c.Selected)
		rep, err := ctx.SettleDefault(tgt, mods...)
		reps = append(reps, rep)
		errs = append(errs, err)
		_, err = ctx.Damage(api.DamageSpec{Target: tgt, From: api.SettleRef{Skill: "qmj_a3"}, Mods: []api.HitMod{{Effect: "no_such_row", Use: api.ModFactor}}})
		errs = append(errs, err)
		_, err = ctx.Damage(api.DamageSpec{Target: tgt, From: api.SettleRef{Skill: "qmj_a3"}, Mods: []api.HitMod{{Effect: "qmj_a3_single_target", Use: 9}}})
		errs = append(errs, err)
		return nil
	}}
	reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"probe": pr}, nil)
	r := newBehaveRig(t, behaveOpts{reg: reg, behaviors: map[string]string{"qmj_a1": "probe"}})
	r.castFully("qmj_a1")

	if !slices.Equal(selected, []int{1}) {
		t.Fatalf("selected %v, want [1]", selected)
	}
	if errs[0] != nil || errs[1] == nil || errs[2] == nil {
		t.Fatalf("errors %v, want nil, unknown row, unknown use", errs)
	}
	if len(*r.log) != 1 {
		t.Fatalf("settlements %d, want only the modified one", len(*r.log))
	}
	d := (*r.log)[0]
	want := []api.HitModStep{{Effect: "qmj_a3_single_target", Use: api.ModFactor, Coefficient: 7000},
		{Effect: "qmj_s1_flaw_burst", Use: api.ModDamageBonus, Coefficient: 3000}}
	if !slices.Equal(d.Mods, want) || !slices.Equal(reps[0].Mods, want) {
		t.Fatalf("detail steps %+v, report steps %+v, want %+v", d.Mods, reps[0].Mods, want)
	}
	base := d.BaseCoefficient
	if f, _ := base.Mul(7000, num.Floor); d.In.Coefficient != f || reps[0].BaseCoefficient != base {
		t.Fatalf("coefficient %d from %d (report base %d)", d.In.Coefficient, base, reps[0].BaseCoefficient)
	}
}
