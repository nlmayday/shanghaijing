package sim

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline/timelinetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// rotationTolerance bounds the gap between the shj-sim rotation dummy on
// the formal configuration and the P0-A14 timeline dummy (G05 alignment).
const rotationTolerance = 0.03

// phaseZeroCoef is the rotation harness's 60 s coefficient per second with
// the dummy's first swing at 0, the phase of the A14 timeline dummy.
func phaseZeroCoef(t *testing.T, e *CombatEnv, m string) float64 {
	t.Helper()
	sc, cs, err := e.rotationSetup(runSpec{Kind: kindRotation, Key: m, Seed: runSeed(1, m, 0)})
	if err != nil {
		t.Fatal(err)
	}
	cs[1].StartAt = 0
	res, err := timeline.Run(e.Kit.Params, sc, cs)
	if err != nil {
		t.Fatal(err)
	}
	limit := float64(e.Matrix.Cells.PVELimit) / num.MillisPerSecond
	return float64(breakdownOf(res, "a").TotalDamage) / float64(cs[0].Panel.Stats[attr.StatAtkMin].Effective) / limit
}

// The 60 s normal-mode coefficient per second of shj-sim rotation (formal
// configuration, G1 ruler body) agrees with the P0-A14 timeline dummy
// within 3% for every manual: the rotation harness must not lose the sect
// mechanics (e.g. 血煞's counters need the dummy's swings to land). Both
// run with the dummy's first swing at 0 (the report spreads the phase by
// seed, DEC-2026-103; that average is logged, not compared). The rotation
// body has the ruler's real mana (04 §9.2) where the A14 dummy has
// unlimited mana: 杀伐 runs dry in the 60 s window and loses one 破军斩 and
// one 御剑突进 (−2.4%, ISS-122).
func TestRotationMatchesTimelineDummy(t *testing.T) {
	e := formalCombat(t)
	rows, err := ManualOutputs(e, CombatOptions{Seed: 1, Seeds: 2})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("..", "rules", "combat", "timeline", "testdata")
	tp, _ := timelinetest.Kernel(t, dir)
	ms := timelinetest.Manuals(t, dir)
	for _, x := range rows {
		m, ok := ms[x.Manual]
		if !ok {
			t.Fatalf("no timeline manual for %s", x.Manual)
		}
		want := timelinetest.Woodpile(t, tp, m, 60_000, false)
		got := phaseZeroCoef(t, e, string(x.Manual))
		dev := got/want - 1
		if math.Abs(dev) > rotationTolerance {
			t.Errorf("%s: rotation %.4f, timeline dummy %.4f (%+.2f%%)", x.Manual, got, want, dev*100)
		}
		t.Logf("%s: rotation phase 0 %.4f, seed-phase mean %.4f, timeline dummy %.4f (%+.2f%%)", x.Manual, got, x.Coef, want, dev*100)
	}
}
