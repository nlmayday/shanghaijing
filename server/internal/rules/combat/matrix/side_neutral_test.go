package matrix

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
)

// sideSwap is the paired outcome of one duel run with the sides as given
// and again with both IDs and sides exchanged (DEC-2026-098): x wins the
// first arrangement only (b), the second only (c).
type sideSwap struct {
	runs, b, c int
}

// zFamily99 is the two-sided normal quantile for a family-wise 99%
// confidence over up to 16 comparisons (Bonferroni: 1 − 0.01/16/2 →
// z ≈ 3.42). A single comparison at 99% would use 2.576.
const zFamily99 = 3.42

// neutral reports whether the paired difference is within statistical
// error: McNemar's sign test on the discordant pairs, |b − c| ≤ z·√(b+c)
// (normal approximation of Binomial(b+c, ½)). In a mirror the swapped run
// is the same fight with the names exchanged, so b and c are the side-0
// and side-1 win counts.
func (s sideSwap) neutral(z float64) bool {
	return math.Abs(float64(s.b-s.c)) <= z*math.Sqrt(float64(s.b+s.c))
}

// swapDuel runs x against y over seeds 1..n, once as (x: "a", side 0;
// y: "b", side 1) and once swapped (x: "b", side 1; y: "a", side 0).
func swapDuel(t *testing.T, d duelRig, x, y build.ManualID, n int) sideSwap {
	t.Helper()
	var s sideSwap
	for seed := 1; seed <= n; seed++ {
		r1 := d.run(t, d.side(t, x, "a", 0), d.side(t, y, "b", 1), uint64(seed))
		r2 := d.run(t, d.side(t, y, "a", 0), d.side(t, x, "b", 1), uint64(seed))
		w1, w2 := r1.WinnerSide == 0, r2.WinnerSide == 1
		switch {
		case w1 && !w2:
			s.b++
		case w2 && !w1:
			s.c++
		}
		s.runs++
	}
	return s
}

// The duel simulation must not depend on side or entity ID (DEC-2026-098):
// exchanging both IDs and sides of a duel and re-running the same seeds
// must leave each manual's win rate unchanged within statistical error —
// every manual's mirror and a few asymmetric pairs, family-wise 99%.
func TestDuelOutcomeIndependentOfSide(t *testing.T) {
	d := newDuelRig(t)
	pairs := [][2]build.ManualID{
		{"SHA", "SHA"}, {"QING", "QING"}, {"JIN", "JIN"}, {"XUE", "XUE"},
		{"DU", "DU"}, {"HUI", "HUI"}, {"QI", "QI"}, {"FENG", "FENG"},
		{"XUE", "SHA"}, {"XUE", "JIN"}, {"HUI", "JIN"}, {"DU", "QI"},
	}
	for _, p := range pairs {
		t.Run(string(p[0])+"_"+string(p[1]), func(t *testing.T) {
			t.Parallel()
			s := swapDuel(t, d, p[0], p[1], sideSwapSeeds)
			t.Logf("%s vs %s: %d seeds, %s wins only as side 0: %d, only as side 1: %d", p[0], p[1], s.runs, p[0], s.b, s.c)
			if !s.neutral(zFamily99) {
				t.Errorf("%s vs %s depends on the side: %s wins %d seeds only as side 0 and %d only as side 1 of %d (|b−c| > %.2f·√(b+c))",
					p[0], p[1], p[0], s.b, s.c, s.runs, zFamily99)
			}
		})
	}
}

// Within one step the two sides' hits resolve symmetrically: in the 血煞
// mirror with identical inputs (no random spread: seed-independent events
// up to the first take-hit), side 0's counter state never differs from
// side 1's at the end of any step of the opening seconds.
func TestXueMirrorCounterSymmetric(t *testing.T) {
	d := newDuelRig(t)
	r := d.run(t, d.side(t, "XUE", "a", 0), d.side(t, "XUE", "b", 1), 1)
	gained := map[string]map[int64]int{"a": {}, "b": {}}
	for _, e := range r.Events {
		if e.Kind == timeline.EventResource && e.At <= 3000 && len(e.Note) > 8 && e.Note[:8] == "counter:" {
			if _, ok := gained[e.Source]; ok {
				gained[e.Source][int64(e.At)]++
			}
		}
	}
	for at, n := range gained["a"] {
		if gained["b"][at] != n {
			t.Errorf("at %d ms side 0 has %d counter events, side 1 %d", at, n, gained["b"][at])
		}
	}
	for at, n := range gained["b"] {
		if gained["a"][at] != n {
			t.Errorf("at %d ms side 1 has %d counter events, side 0 %d", at, n, gained["a"][at])
		}
	}
}
