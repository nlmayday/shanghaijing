package matrix

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// sideSwap is the paired outcome of one duel run with the sides as given
// and again with both IDs and sides exchanged (DEC-2026-098): x wins the
// first arrangement only (b), the second only (c).
type sideSwap struct {
	runs, b, c int
	kills      int // first-arrangement runs that ended by a kill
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
	return swapDuelIn(t, d, x, y, n, nil)
}

// swapDuelIn is swapDuel in a positional scenario (nil: the near start).
func swapDuelIn(t *testing.T, d duelRig, x, y build.ManualID, n int, s *timeline.Space) sideSwap {
	t.Helper()
	var sw sideSwap
	for seed := 1; seed <= n; seed++ {
		r1 := d.runIn(t, d.side(t, x, "a", 0), d.side(t, y, "b", 1), uint64(seed), s)
		r2 := d.runIn(t, d.side(t, y, "a", 0), d.side(t, x, "b", 1), uint64(seed), s)
		w1, w2 := r1.WinnerSide == 0, r2.WinnerSide == 1
		switch {
		case w1 && !w2:
			sw.b++
		case w2 && !w1:
			sw.c++
		}
		if r1.EndReason == timeline.EndKill {
			sw.kills++
		}
		sw.runs++
	}
	return sw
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

// sideBodyRadius is WORLD-RUNTIME-V1 world_runtime.body_radius_m (0.5 m,
// ISS-169) for the positional scenarios below.
const sideBodyRadius = 500

// The same holds with positions (P1-A21): the far start (COMBAT-MATRIX-V1
// duels.far_start_m) on open ground and with a wall across the middle,
// placed symmetrically, so swapping IDs and sides mirrors the field. Fights
// must actually happen (kills, not stand-offs).
func TestDuelOutcomeIndependentOfSidePositional(t *testing.T) {
	d := newDuelRig(t)
	if d.p.Duels.FarStart != 10_000 {
		t.Fatalf("far start %d, want 10 m (DEC-2026-106⑦)", d.p.Duels.FarStart)
	}
	open := &timeline.Space{Start: d.p.Duels.FarStart, BodyRadius: sideBodyRadius}
	walled := *open
	walled.Obstacles = []timeline.Box{{Min: geom.Pt{X: -500, Y: -1500}, Max: geom.Pt{X: 500, Y: 1500}}}
	r := d.runIn(t, d.side(t, "SHA", "a", 0), d.side(t, "SHA", "b", 1), 1, open)
	for _, e := range r.Events {
		if e.Kind == timeline.EventCast {
			if e.At == 0 {
				t.Fatalf("杀伐 cast %s at 0 ms from 10 m: the far start is not apart", e.Skill)
			}
			break
		}
	}
	around := d.runIn(t, d.side(t, "SHA", "a", 0), d.side(t, "SHA", "b", 1), 1, &walled)
	if walked(around, "a") <= walked(r, "a") {
		t.Fatalf("杀伐 walked %d mm around the wall, %d mm in the open: the wall changed nothing", walked(around, "a"), walked(r, "a"))
	}
	pairs := [][2]build.ManualID{{"SHA", "SHA"}, {"FENG", "FENG"}, {"XUE", "XUE"}, {"DU", "DU"}, {"SHA", "FENG"}, {"XUE", "DU"}}
	for name, s := range map[string]*timeline.Space{"far": open, "obstacle": &walled} {
		for _, p := range pairs {
			t.Run(name+"_"+string(p[0])+"_"+string(p[1]), func(t *testing.T) {
				t.Parallel()
				sw := swapDuelIn(t, d, p[0], p[1], sideSwapSeeds/4, s)
				t.Logf("%s %s vs %s: %d seeds, %d kills, only as side 0: %d, only as side 1: %d", name, p[0], p[1], sw.runs, sw.kills, sw.b, sw.c)
				if sw.kills == 0 {
					t.Errorf("%s %s vs %s: no run ended by a kill — the sides never fought", name, p[0], p[1])
				}
				if !sw.neutral(zFamily99) {
					t.Errorf("%s %s vs %s depends on the side: %d only as side 0, %d only as side 1 of %d", name, p[0], p[1], sw.b, sw.c, sw.runs)
				}
			})
		}
	}
}

// walked is the distance a combatant walked: its travel less its
// displacements (a dash the wall cuts short is not a detour; P1-D18).
func walked(r timeline.Result, id string) num.Millimetres {
	w := travel(r, id)
	for _, e := range r.Events {
		if e.Kind == timeline.EventDisplace && e.Source == id {
			w -= num.Millimetres(combat.Isqrt(geom.Dist2(e.Pos, e.To)))
		}
	}
	return w
}

func travel(r timeline.Result, id string) num.Millimetres {
	for _, b := range r.Breakdown {
		if b.CombatantID == id {
			return b.Travel
		}
	}
	return 0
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
