package resolve_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
)

// Single-hit modifiers (combat-and-items.md rule D6) enter at fixed
// steps: FACTOR rows multiply the skill coefficient by their product
// (each product and the use floored, as the timeline binding), and
// DAMAGE_BONUS rows add their coefficient as basis points to the
// attacker's output group. The detail records each step and the values
// before them, and the hit is the formula library's on the recorded
// input.
func TestResolveHitMods(t *testing.T) {
	r := newResolver(t, nil)
	mods := []api.HitModStep{
		{Effect: "single", Use: api.ModFactor, Coefficient: 7000},
		{Effect: "without", Use: api.ModFactor, Coefficient: 8000},
		{Effect: "burst", Use: api.ModDamageBonus, Coefficient: 3000},
	}
	atk := tcAttacker(map[attr.StatID]int64{attr.StatDamageBonus: 500})
	in := resolve.Input{EventID: 9, HitSeq: 1, Attacker: atk, Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60}),
		Contract: &tcSkill, Scene: combat.ScenePVE, Mods: mods}
	d := mustResolve(t, r, in).Clone()
	// factor 0.7 × 0.8 = 0.56; 1.5 × 0.56 = 0.84
	if d.In.Coefficient != 8400 || d.BaseCoefficient != 15000 {
		t.Fatalf("coefficient %d (base %d), want 8400 from 15000", d.In.Coefficient, d.BaseCoefficient)
	}
	i, _ := attr.StatDamageBonus.Index()
	if d.In.Attacker.Values[i] != 3500 || d.BaseDamageBonus != 500 {
		t.Fatalf("damage bonus %d (base %d), want 3500 from 500", d.In.Attacker.Values[i], d.BaseDamageBonus)
	}
	if !slices.Equal(d.Mods, mods) {
		t.Fatalf("modifier steps %+v, want %+v", d.Mods, mods)
	}
	if atk.Stats.Values[i] != 500 {
		t.Fatal("the attacker's panel was changed")
	}
	want, err := combat.ResolveHit(formalBundle(t).Combat.Params, d.In, contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	if want.Final != d.Hit.Final || want.Raw != d.Hit.Raw {
		t.Fatalf("hit %+v, formula on the recorded input %+v", d.Hit, want)
	}

	// Without modifiers the hit is unchanged and records no step.
	in.Mods = nil
	plain := mustResolve(t, r, in)
	if plain.In.Coefficient != 15000 || plain.In.Attacker.Values[i] != 500 || len(plain.Mods) != 0 {
		t.Fatalf("unmodified hit %d / %d / %v", plain.In.Coefficient, plain.In.Attacker.Values[i], plain.Mods)
	}
}
