package combattest

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// formulaHit recomputes hit h with the formula library from the inputs
// the settlement recorded (resolve.Detail.In, or Tick and Dot for a
// periodic tick) and the run's streams.
func (f *fixture) formulaHit(h Hit) (combat.HitResult, error) {
	f.tb.Helper()
	if h.idx < 0 || h.idx >= len(f.details) {
		f.fatalf("hit %+v is not from this fixture", h)
	}
	d := f.details[h.idx]
	p := f.env.bundle.Combat.Params
	if d.Periodic {
		return combat.DotTick(p, d.Dot, d.Tick, f.streams)
	}
	return combat.ResolveHit(p, d.In, f.streams)
}

// AssertFormula checks a hit against the formula library recomputed from
// the same inputs ("等于公式库的结果", test-range.md §4): the attack
// sample, raw, mitigated and final damage, crit and block.
func (f *fixture) AssertFormula(h Hit) {
	f.tb.Helper()
	want, err := f.formulaHit(h)
	if err != nil {
		f.fatalf("formula: %v", err)
	}
	got := h.Report.Hit
	if got.AttackSample != want.AttackSample || got.Raw != want.Raw || got.Mitigated != want.Mitigated || got.Final != want.Final ||
		got.Critical != want.Critical || got.Blocked != want.Blocked {
		f.fatalf("hit %d of %s on %d: settled %+v, formula library %+v", h.idx, h.Ref.Skill, h.Report.Target, got, want)
	}
	f.assertMods(h)
}

// assertMods restores a hit's single-hit modifier steps (combat-and-items.md
// rule D6): from the row coefficient and the attacker's DAMAGE_BONUS before
// them, each step's value must be its effects row's coefficient_fp and the
// steps must give exactly the recorded formula input.
func (f *fixture) assertMods(h Hit) {
	f.tb.Helper()
	d := f.details[h.idx]
	if d.Periodic || len(d.Mods) == 0 {
		return
	}
	factor := num.RatioOne
	bonus := d.BaseDamageBonus
	for _, m := range d.Mods {
		row, ok := f.book.Effect(string(m.Effect))
		switch {
		case !ok:
			f.fatalf("hit %d: modifier step %+v names no effects row", h.idx, m)
		case m.Use == api.ModStacks && (m.Coefficient != num.RatioFP(m.Stacks)*num.RatioOne || row.Flat > 0 && int64(m.Stacks) > row.Flat):
			f.fatalf("hit %d: stacks step %+v is not its layers within the row's flat_value %d", h.idx, m, row.Flat)
		case m.Use != api.ModStacks && row.Coef != m.Coefficient:
			f.fatalf("hit %d: modifier step %+v is not its effects row's coefficient_fp", h.idx, m)
		}
		switch m.Use {
		case api.ModFactor, api.ModStacks:
			factor, _ = factor.Mul(m.Coefficient, num.Floor)
		case api.ModDamageBonus:
			bonus += int64(m.Coefficient)
		}
	}
	coef, _ := d.BaseCoefficient.Mul(factor, num.Floor)
	i, _ := attr.StatDamageBonus.Index()
	if coef != d.In.Coefficient || bonus != d.In.Attacker.Values[i] {
		f.fatalf("hit %d: modifier steps %+v from coefficient %d and DAMAGE_BONUS %d give %d and %d, recorded %d and %d",
			h.idx, d.Mods, d.BaseCoefficient, d.BaseDamageBonus, coef, bonus, d.In.Coefficient, d.In.Attacker.Values[i])
	}
}

// AssertStacks checks the layers of status s on e.
func (f *fixture) AssertStacks(e api.EntityID, s api.StatusID, want int) {
	f.tb.Helper()
	if got := f.Stacks(e, s); got != want {
		f.fatalf("entity %d has %d layers of %s, want %d", e, got, s, want)
	}
}

// AssertPosition checks e within tolerance of want.
func (f *fixture) AssertPosition(e api.EntityID, want api.Vec2, tolerance num.Millimetres) {
	f.tb.Helper()
	got := f.Position(e)
	if geom.Dist2(pt(got), pt(want)) > int64(tolerance)*int64(tolerance) {
		f.fatalf("entity %d at %+v, want %+v ± %d mm", e, got, want, tolerance)
	}
}
