package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// modded settles each hit with the single-target factor and the 破绽 burst
// bonus rows.
type modded struct{ api.BaseSkill }

func (modded) OnHit(ctx api.Context, _ api.Cast, tgt api.EntityID) error {
	_, err := ctx.SettleDefault(tgt, api.HitMod{Effect: "qmj_a3_single_target", Use: api.ModFactor},
		api.HitMod{Effect: "qmj_s1_flaw_burst", Use: api.ModDamageBonus})
	return err
}

// A hit with single-hit modifiers reports each step, and AssertFormula
// restores them: the recorded coefficient and output group must follow
// from the row values and the steps, or the assertion fails.
func TestAssertFormulaRestoresHitMods(t *testing.T) {
	reg := api.NewRegistry()
	if err := reg.RegisterSkill("modded", modded{}); err != nil {
		t.Fatal(err)
	}
	rec := &recTB{TB: t}
	f := New(rec, Options{Registry: reg, Behaviors: map[api.SkillID]api.BehaviorID{"qmj_a1": "modded"}}).(*fixture)
	me := f.Caster(CasterSpec{Class: "qmj", Node: 5, Skills: []api.SkillID{"qmj_a1"}})
	f.Dummy(DummySpec{HPMax: 1_000_000, At: api.Vec2{X: 2000}})
	f.Cast(me, "qmj_a1", Aim{Facing: 0})
	f.Advance(1000)
	hs := f.Hits()
	if len(hs) != 1 || len(hs[0].Report.Mods) != 2 || hs[0].Report.Mods[1].Coefficient != 3000 {
		t.Fatalf("hits %+v", hs)
	}
	f.AssertFormula(hs[0])
	if rec.failed {
		t.Fatal("a faithful modified hit failed the formula check")
	}

	// A coefficient the steps do not explain: the formula still agrees
	// with the recorded input, the step check does not.
	d := &f.details[hs[0].idx]
	d.In.Coefficient++
	d.Hit = hs[0].Report.Hit
	if want, err := f.formulaHit(hs[0]); err == nil {
		f.hits[hs[0].idx].Report.Hit = want
	}
	f.AssertFormula(f.hits[hs[0].idx])
	if !rec.failed {
		t.Fatal("a coefficient the modifier steps do not explain passed the check")
	}
}
