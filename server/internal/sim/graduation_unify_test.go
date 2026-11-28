package sim

import (
	"math"
	"strings"
	"testing"
)

// DEC-2026-099 item 1: one band judgement. graduation (D14) and
// graduation-conds judge the same six conditions with band.Stock on the
// same random stream, so for the same input and seed every band's hours
// agree exactly (tolerance 1e-9 h).
func TestUnifiedJudgementAgrees(t *testing.T) {
	ci := condInput(t, unifyChars)
	targets, err := ci.Grad.Targets()
	if err != nil {
		t.Fatal(err)
	}
	sc := BaseGradScenario()
	for _, tg := range targets {
		d14, err := GraduationCycles(ci.Grad, sc, []GradTarget{tg})
		if err != nil {
			t.Fatal(err)
		}
		cr, err := CondCyclesTarget(ci, sc, tg)
		if err != nil {
			t.Fatal(err)
		}
		if len(cr.Rows) != condMasks {
			t.Fatalf("%s: %d condition rows", tg.name(), len(cr.Rows))
		}
		all := cr.Rows[condMasks-1].Hours
		got := d14[0].Hours
		if math.Abs(got.P50-all.P50) > 1e-9 || math.Abs(got.P90-all.P90) > 1e-9 {
			t.Errorf("%s: graduation P50/P90 %.3f/%.3f, graduation-conds %.3f/%.3f", tg.name(), got.P50, got.P90, all.P50, all.P90)
		}
	}
}

// DEC-2026-099 item 2: the enhancement share is judged on the simulated
// P50 against 00 §9 item 4; a share outside the red line is "待裁决".
func TestEnhanceShareJudgedOnSim(t *testing.T) {
	in := gradInput(t, unifyChars)
	targets, err := in.Targets()
	if err != nil {
		t.Fatal(err)
	}
	res, err := GraduationCycles(in, BaseGradScenario(), targets)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range res {
		within := c.ShareSim >= c.ShareMin && c.ShareSim <= c.ShareMax
		if c.ShareSimWithin != within {
			t.Errorf("%s: sim share %.4f in %.2f–%.2f, ShareSimWithin %v", c.Target.name(), c.ShareSim, c.ShareMin, c.ShareMax, c.ShareSimWithin)
		}
		want := shareVerdictWithin
		if !within {
			want = shareVerdictPending
		}
		if got := shareVerdict(c); got != want {
			t.Errorf("%s: verdict %q, want %q", c.Target.name(), got, want)
		}
	}
	md := func() string {
		secs, _, err := baseSections(in, BaseGradScenario(), res)
		if err != nil {
			t.Fatal(err)
		}
		return Report{Sections: secs}.Markdown()
	}()
	if !strings.Contains(md, "share_sim_verdict") {
		t.Error("enhancement section has no simulated-share verdict column")
	}
}
