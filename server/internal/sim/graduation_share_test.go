package sim

import (
	"math"
	"testing"
)

// DEC-2026-102 (00 §9 item 4): the enhancement share is enhancement hours
// ÷ max(simulated P50, 00 §5 target P50). G1 炼气 and 筑基 finish faster than
// their targets, so their share is taken on the target (0.60 ÷ 2 ≈ 0.30,
// 0.625 ÷ 3 ≈ 0.21) and is within the red line; G2 and G3 run slower than
// their targets, so their share stays on the simulated P50.
func TestEnhanceShareDenominatorIsLarger(t *testing.T) {
	in := gradInput(t, unifyChars)
	targets, err := in.Targets()
	if err != nil {
		t.Fatal(err)
	}
	res, err := GraduationCycles(in, BaseGradScenario(), targets)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"G1.lianqi": 0.30, "G1.zhuji": 0.2083}
	seen := 0
	for _, c := range res {
		if w, ok := want[c.Target.name()]; ok {
			seen++
			if math.Abs(c.ShareSim-w) > 0.005 {
				t.Errorf("%s: share %.4f, want ≈ %.4f (enhance %.3f h ÷ max(sim %.3f, target %.1f))", c.Target.name(), c.ShareSim, w, c.EnhanceHours, c.Hours.P50, c.TargetP50)
			}
			if !c.ShareSimWithin || shareVerdict(c) != shareVerdictWithin {
				t.Errorf("%s: share %.4f within %v, verdict %q", c.Target.name(), c.ShareSim, c.ShareSimWithin, shareVerdict(c))
			}
		}
		if c.Target.Band != "G1" && c.EnhanceHours > 0 && c.Hours.P50 > c.TargetP50 {
			if got := c.EnhanceHours / c.Hours.P50; math.Abs(c.ShareSim-got) > 1e-12 {
				t.Errorf("%s: share %.4f, want simulated %.4f (sim slower than target)", c.Target.name(), c.ShareSim, got)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("found %d of %d G1 rows", seen, len(want))
	}
}
