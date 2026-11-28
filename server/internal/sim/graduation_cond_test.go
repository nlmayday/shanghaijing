package sim

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

func condInput(t *testing.T, chars int64) CondInput {
	t.Helper()
	ci, err := NewCondInput(gradInput(t, chars), formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	return ci
}

// The aptitude thresholds of G2/G3 (1.12, 1.20) read 9.5% and 3.5% of the
// natural aptitude distribution (07 §5: uniform inside each band).
func TestCondAptitudeShares(t *testing.T) {
	ci := condInput(t, 10)
	for thr, want := range map[int64]float64{11200: 0.095, 12000: 0.035, 9000: 1} {
		if got := ci.Grad.Cond.aptShare(thr); math.Abs(got-want) > 1e-9 {
			t.Errorf("P(aptitude ≥ %d) = %.6f, want %.6f", thr, got, want)
		}
	}
}

// Condition decomposition: enhancement alone is the F_G hours; adding a
// condition never shortens a character's time (common random numbers), so
// every percentile is monotone in the condition set; the set condition
// alone agrees with the existing TargetSet run within 5% (both models take
// every equipment draw of a team-boss kill).
func TestCondDecomposition(t *testing.T) {
	ci := condInput(t, condDecompChars)
	for _, b := range []build.Band{build.BandG2, build.BandG3} {
		res, err := CondCycles(ci, BaseGradScenario(), b)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != condMasks {
			t.Fatalf("%s: %d rows, want %d", b, len(res.Rows), condMasks)
		}
		if got := res.Rows[CondEnhance].Hours.P50; math.Abs(got-res.EnhanceHours) > 1e-9 || got <= 0 {
			t.Errorf("%s: enhancement-only P50 %.3f, want %.3f", b, got, res.EnhanceHours)
		}
		for m := range CondMask(condMasks) {
			for bit := CondSet; bit <= CondSoul; bit <<= 1 {
				if m&bit != 0 {
					continue
				}
				lo, hi := res.Rows[m].Hours, res.Rows[m|bit].Hours
				if hi.P50 < lo.P50 || hi.P90 < lo.P90 {
					t.Errorf("%s: mask %s→%s lowers P50/P90 (%.1f/%.1f → %.1f/%.1f)", b, m, m|bit, lo.P50, lo.P90, hi.P50, hi.P90)
				}
			}
		}
	}
	if !condCompareRuns {
		return
	}
	g3 := ci.Grad
	g3.Characters = condDecompChars
	bd, _ := g3.band(build.BandG3)
	set, err := GraduationCycles(g3, BaseGradScenario(), []GradTarget{{Band: build.BandG3, Realm: bd.JudgeRealm, Kind: TargetSet}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := CondCycles(ci, BaseGradScenario(), build.BandG3)
	if err != nil {
		t.Fatal(err)
	}
	want, got := set[0].Items.P50, res.Rows[CondSet].Hours.P50
	if math.Abs(got-want)/want > 0.05 {
		t.Errorf("G3 set-only P50 %.1f, TargetSet run %.1f", got, want)
	}
}

// The report has the decomposition, trade, supply and direction tables;
// the supply total of set pieces is positive for both bands.
func TestGraduationCondsReport(t *testing.T) {
	rep, err := GraduationConds(condInput(t, condReportChars))
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sections) != 5 {
		t.Fatalf("%d sections, want 2 decompositions, trade, supply, directions", len(rep.Sections))
	}
	if n := len(rep.Sections[0].Rows); n != 28 {
		t.Errorf("decomposition has %d rows, want 6 singles + 15 pairs + 6 all-but-one + all", n)
	}
	if n := len(rep.Sections[2].Rows); n != 2*len(CondTradeBPS) {
		t.Errorf("trade table has %d rows", n)
	}
	for _, row := range rep.Sections[3].Rows {
		if row[1] == "total" && row[4] == "0.00000" {
			t.Errorf("%s: no set supply", row[0])
		}
	}
}

// Same seed, same rows.
func TestCondDeterministic(t *testing.T) {
	ci := condInput(t, condDetermChars)
	a, err := CondCycles(ci, BaseGradScenario(), build.BandG2)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CondCycles(ci, BaseGradScenario(), build.BandG2)
	if err != nil {
		t.Fatal(err)
	}
	for i := range a.Rows {
		if a.Rows[i] != b.Rows[i] {
			t.Fatalf("row %d differs: %+v vs %+v", i, a.Rows[i], b.Rows[i])
		}
	}
}
