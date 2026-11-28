package sim

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline/timelinetest"
)

// rotationTolerance bounds the gap between the shj-sim rotation dummy on
// the formal configuration and the P0-A14 timeline dummy (G05 alignment).
const rotationTolerance = 0.03

// The 60 s normal-mode coefficient per second of shj-sim rotation (formal
// configuration, G1 ruler body) agrees with the P0-A14 timeline dummy
// within 3% for every manual: the rotation harness must not lose the sect
// mechanics (e.g. 血煞's counters need the dummy's swings to land). The
// rotation body has the ruler's real mana (04 §9.2) where the A14 dummy has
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
		dev := x.Coef/want - 1
		if math.Abs(dev) > rotationTolerance {
			t.Errorf("%s: rotation %.4f, timeline dummy %.4f (%+.2f%%)", x.Manual, x.Coef, want, dev*100)
		}
		t.Logf("%s: rotation %.4f, timeline dummy %.4f (%+.2f%%)", x.Manual, x.Coef, want, dev*100)
	}
}
