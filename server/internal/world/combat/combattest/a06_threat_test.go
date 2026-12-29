package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-A06 threat (02_requirements/10 §4): H = 有效生命伤害 + 0.5×有效治疗 +
// 0.25×有效承伤 + 技能固定仇恨; 镇岳 skill hits ×3, 镇岳击's fixed threat
// not. Factors and weights come from configuration
// (classes.skill_hit_threat_factor_fp, WORLD-RUNTIME-V1 threat_*).

// threatOn is p's threat on monster m (ThreatScale units).
func (f *fixture) threatOn(m, p api.EntityID) int64 { return ai.Threat(f.ent(m), entity.ID(p)) }

// wantThreat is p's expected threat on m from the fixture's hits: its hits
// on m times factor, plus a quarter of what m dealt it (no decay: the
// tests read within the first decay interval).
func (f *fixture) wantThreat(m, p api.EntityID, factor num.RatioFP) int64 {
	var want int64
	for _, h := range f.hits {
		switch {
		case h.Source == p && h.Report.Target == m:
			want += combat.ThreatOfHit(h.Report.Applied.HPDamage, factor)
		case h.Source == m && h.Report.Target == p:
			want += combat.ThreatOfTaken(f.env.aiRules.Threat, h.Report.Applied.HPDamage)
		}
	}
	return want
}

// The weights and the 镇岳 factor are the configured ones.
func TestA06ThreatConfiguration(t *testing.T) {
	f := New(t, Options{}).(*fixture)
	if w := f.env.aiRules.Threat; w.HealBPS != 5000 || w.TakenBPS != 2500 {
		t.Fatalf("threat weights %+v, want heal 5000 taken 2500 (10 §4)", w)
	}
	if got := f.book.HitThreatFactor("zyw"); got != 30000 {
		t.Fatalf("镇岳 hit factor %d, want 30000", got)
	}
	if got := f.book.HitThreatFactor("qmj"); got != num.RatioOne {
		t.Fatalf("青冥 hit factor %d, want 1", got)
	}
}

// A 镇岳 basic attack (崩山拳 included, 04 §6.1) makes three times its
// effective HP damage in threat; a 青冥 basic attack once. Damage the
// monster deals back adds a quarter of it as damage taken.
func TestA06ThreatTankHitTripled(t *testing.T) {
	f := New(t, Options{}).(*fixture)
	tank := f.Caster(CasterSpec{Class: "zyw", Node: 1})
	sword := f.Caster(CasterSpec{Class: "qmj", Node: 1, At: api.Vec2{Y: 100_000}})
	m1 := api.EntityID(f.quiet("m101", api.Vec2{X: 1500}, nil).ID)
	m2 := api.EntityID(f.quiet("m101", api.Vec2{X: 1500, Y: 100_000}, nil).ID)
	f.Cast(tank, "zyw_a0", Aim{Target: m1})
	f.Cast(sword, "qmj_a0", Aim{Target: m2})
	f.Advance(600)
	if len(f.hitsBy(tank, "zyw_a0")[m1]) != 1 || len(f.hitsBy(sword, "qmj_a0")[m2]) != 1 {
		t.Fatalf("hits %+v", f.hits)
	}
	if got, want := f.threatOn(m1, tank), f.wantThreat(m1, tank, 30000); got != want || want == 0 {
		t.Fatalf("镇岳 threat %d, want %d (×3)", got, want)
	}
	if got, want := f.threatOn(m2, sword), f.wantThreat(m2, sword, num.RatioOne); got != want || want == 0 {
		t.Fatalf("青冥 threat %d, want %d (×1)", got, want)
	}
}

// fixedThreat is the F-line 镇岳击 handler as a test module: on landing it
// asks the kernel for the row's fixed threat (AddFixedThreat).
type fixedThreat struct{ api.BaseEffect }

func (fixedThreat) OnApply(ctx api.Context, e api.EffectInstance) error {
	_, err := ctx.AddFixedThreat(e.Holder, e.Source, e.Effect)
	return err
}

// 镇岳击 hits ×3, then its row zyw_a1_threat adds 20% of the target's
// current highest threat (coefficient_fp 2000), which is not multiplied.
func TestA06FixedThreatNotTripled(t *testing.T) {
	reg := api.NewRegistry()
	if err := reg.RegisterEffect("fixed_threat", fixedThreat{}); err != nil {
		t.Fatal(err)
	}
	f := New(t, Options{Registry: reg}).(*fixture)
	tank := f.Caster(CasterSpec{Class: "zyw", Node: 5, Skills: []api.SkillID{"zyw_a1"}})
	m := api.EntityID(f.quiet("m101", api.Vec2{X: 1500}, nil).ID)
	f.Cast(tank, "zyw_a1", Aim{})
	f.Advance(450) // windup 400: the hit lands, the monster has not bitten yet
	hs := f.hitsBy(tank, "zyw_a1")[m]
	if len(hs) != 1 {
		t.Fatalf("zyw_a1 hits %+v", f.hits)
	}
	hit := combat.ThreatOfHit(hs[0].Report.Applied.HPDamage, 30000)
	want := hit + combat.FixedThreat(hit, 2000)
	if got := f.threatOn(m, tank); got != want {
		t.Fatalf("threat %d, want %d = hit %d + 20%% fixed (×1, not ×3)", got, want, hit)
	}
}

// An effective heal on a player a monster is fighting puts the healer on
// that monster's table with half the heal; an overheal (target full) adds
// nothing.
func TestA06HealThreat(t *testing.T) {
	f := New(t, Options{}).(*fixture)
	ally := f.Caster(CasterSpec{Class: "qmj", Node: 5})
	healer := f.Caster(CasterSpec{Class: "bcd", Node: 5, At: api.Vec2{Y: 3000}})
	m := api.EntityID(f.quiet("m101", api.Vec2{X: 1500}, nil).ID)
	f.Cast(ally, "qmj_a0", Aim{Target: m}) // the monster now fights ally
	f.Advance(200)
	if f.threatOn(m, ally) == 0 {
		t.Fatal("ally not on the monster's table")
	}

	f.ApplyEffect(healer, ally, "bcd_a2_heal") // full HP: overheal only
	if got := f.threatOn(m, healer); got != 0 {
		t.Fatalf("overheal made threat %d", got)
	}
	a := f.ent(ally)
	a.Combat.HP -= 300
	before := a.Combat.HP
	f.ApplyEffect(healer, ally, "bcd_a2_heal")
	eff := a.Combat.HP - before
	if eff <= 0 {
		t.Fatalf("no effective heal")
	}
	if got, want := f.threatOn(m, healer), combat.ThreatOfHeal(f.env.aiRules.Threat, eff); got != want {
		t.Fatalf("healer threat %d, want %d (half of %d)", got, want, eff)
	}
}

// A monster hitting a player on its table adds a quarter of the
// effective HP damage taken to that player's row.
func TestA06TakenThreat(t *testing.T) {
	f := New(t, Options{}).(*fixture)
	p := f.Caster(CasterSpec{Class: "qmj", Node: 1})
	m := f.Monster("m101", api.Vec2{X: 1500}) // pulls p by its aggro radius
	var bites []Hit
	for f.Now() < 3000 && len(bites) == 0 {
		f.Advance(50)
		bites = f.hitsBy(m, "n01_bite")[p]
	}
	if len(bites) != 1 || bites[0].Report.Applied.HPDamage <= 0 {
		t.Fatalf("bites %+v", f.hits)
	}
	want := combat.ThreatOfTaken(f.env.aiRules.Threat, bites[0].Report.Applied.HPDamage)
	if got := f.threatOn(m, p); got != want && got != combat.DecayThreat(f.env.aiRules.Threat, want, 1) {
		t.Fatalf("taken threat %d, want %d", got, want)
	}
}
