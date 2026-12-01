package combattest

import (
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
