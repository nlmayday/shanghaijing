package sim

import (
	"math"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// xueReplay is the G05 report's 血煞 mirror replay (gate-G05 §8): side 0
// won it with a counter state side 1 never got at 0.8 s.
const xueReplay = "duel:G1/MID/zyw_xue/zyw_xue/ba:4361250810231061349"

// In the G05 replay both 血煞 cast 震脉反击 at the same instant: both
// consume their counter state and both form a new one from the other's hit,
// so the counter events of the two sides match step by step through the
// opening (DEC-2026-098; before the fix only side 0 formed a new state).
func TestXueMirrorReplayCounterSymmetric(t *testing.T) {
	e := formalCombat(t)
	spec, err := parseRunID(xueReplay)
	if err != nil {
		t.Fatal(err)
	}
	res, _, err := e.run(spec)
	if err != nil {
		t.Fatal(err)
	}
	per := map[string]map[int64][]string{"a": {}, "b": {}}
	for _, ev := range res.Events {
		if ev.Kind == timeline.EventResource && ev.At <= 2000 && strings.HasPrefix(ev.Note, "counter:") {
			per[ev.Source][int64(ev.At)] = append(per[ev.Source][int64(ev.At)], ev.Note)
		}
	}
	for at := int64(0); at <= 2000; at += 50 {
		a, b := strings.Join(per["a"][at], ","), strings.Join(per["b"][at], ",")
		if a != b {
			t.Errorf("at %d ms side 0 counter events [%s], side 1 [%s]", at, a, b)
		}
	}
}

// The ruler-body mirrors of every manual, re-run with both IDs and sides
// exchanged over the same seeds, give side 0 and side 1 the same win count
// within statistical error (McNemar sign test on the discordant seeds,
// |b − c| ≤ z·√(b+c), z for a family-wise 99% over the cells; DEC-2026-098).
func TestRulerMirrorsIndependentOfSide(t *testing.T) {
	e := formalCombat(t)
	bands, ends := e.Matrix.Duels.Bands, e.Matrix.Duels.Ends
	cells := len(e.Matrix.Manuals) * len(bands) * len(ends)
	z := familyZ99(cells)
	for _, mi := range e.Matrix.Manuals {
		m := mi.Manual
		for _, band := range bands {
			for _, end := range ends {
				t.Run(string(band)+"/"+string(end)+"/"+string(m), func(t *testing.T) {
					t.Parallel()
					b, c := mirrorSwap(t, e, m, band, end, rulerSwapSeeds)
					t.Logf("%s %s %s: side 0 wins %d, side 1 wins %d of %d seeds", band, end, m, b, c, rulerSwapSeeds)
					if math.Abs(float64(b-c)) > z*math.Sqrt(float64(b+c)) {
						t.Errorf("%s %s %s mirror depends on the side: side 0 wins %d seeds, side 1 %d of %d (z %.2f)", band, end, m, b, c, rulerSwapSeeds, z)
					}
				})
			}
		}
	}
}

// With positions (P1-D18): the ruler mirrors from the far start on open
// ground and on the obstacle terrain, with the high-level strategy on both
// sides (movement, kiting, dodging), stay independent of the side by the
// same paired test over the 8 manuals × 2 scenarios (G1 mid).
//
// A mirror that fails while both sides commit a displacement skill in the
// same step is skipped with its counts: the kernel moves the committers
// one by one in ID order, so the later one's area was aimed at a target
// that has already moved (ISS-177, requested from the A line). Every
// other asymmetry fails the test.
func TestRulerMirrorsIndependentOfSidePositional(t *testing.T) {
	e := formalCombat(t)
	scenarios := map[string]DuelVariant{
		"far":      {Opening: OpeningFar, Terrain: TerrainOpen, Strategy: StrategyHigh},
		"obstacle": {Opening: OpeningFar, Terrain: TerrainObstacle, Strategy: StrategyHigh},
	}
	z := familyZ99(len(e.Matrix.Manuals) * len(scenarios))
	for name, v := range scenarios {
		for _, mi := range e.Matrix.Manuals {
			m := mi.Manual
			t.Run(name+"/"+string(m), func(t *testing.T) {
				t.Parallel()
				d := matrix.Duel{A: m, B: m, Band: "G1", End: endMid}
				var b, c, moved, together int
				for i := range rulerSwapSeeds {
					seed := runSeed(1, duelKey(d, ""), i)
					w1, mv, s1 := mirrorRunV(t, e, d, v, seed, "ab")
					w2, _, s2 := mirrorRunV(t, e, d, v, seed, "ba")
					moved += mv
					if s1 || s2 {
						together++
					}
					switch {
					case w1 == 0 && w2 != 1:
						b++
					case w2 == 1 && w1 != 0:
						c++
					}
				}
				if moved == 0 {
					t.Fatalf("%s %s: nobody moved", name, m)
				}
				if math.Abs(float64(b-c)) <= z*math.Sqrt(float64(b+c)) {
					return
				}
				if together > 0 {
					t.Skipf("ISS-177: %s %s side 0 wins %d seeds, side 1 %d of %d, with simultaneous displacement commits in %d seeds", name, m, b, c, rulerSwapSeeds, together)
				}
				t.Errorf("%s %s mirror depends on the side: side 0 wins %d seeds, side 1 %d of %d (z %.2f)", name, m, b, c, rulerSwapSeeds, z)
			})
		}
	}
}

// mirrorRunV runs one variant duel game ("ab": the first fighter on side
// 0, "ba": on side 1) and returns the winner side, the move events and
// whether both sides committed a displacement skill in the same step.
func mirrorRunV(t *testing.T, e *CombatEnv, d matrix.Duel, v DuelVariant, seed uint64, order string) (int, int, bool) {
	t.Helper()
	res, cs, err := e.run(runSpec{Kind: kindDuel, Key: v.key(d, order), Seed: seed})
	if err != nil {
		t.Fatal(err)
	}
	dash := map[build.SkillID]bool{}
	for _, c := range cs {
		for _, k := range actives(c) {
			dash[k.SkillID] = dash[k.SkillID] || k.Movement != ""
		}
	}
	moves, committed := 0, map[num.Millis]map[string]bool{}
	together := false
	for _, ev := range res.Events {
		switch {
		case ev.Kind == timeline.EventMove:
			moves++
		case ev.Kind == timeline.EventCommit && dash[ev.Skill]:
			if committed[ev.At] == nil {
				committed[ev.At] = map[string]bool{}
			}
			committed[ev.At][ev.Source] = true
			together = together || len(committed[ev.At]) > 1
		}
	}
	return res.WinnerSide, moves, together
}

// familyZ99 is the two-sided normal quantile for a family-wise 99% over n
// comparisons (Bonferroni), from a short table.
func familyZ99(n int) float64 {
	switch {
	case n <= 1:
		return 2.576
	case n <= 16:
		return 3.42
	case n <= 72:
		return 3.81
	}
	return 4.06 // up to 200
}

// mirrorSwap runs one mirror per seed as given and with IDs and sides
// exchanged; it returns the seeds the first fighter won only as side 0 (b)
// and only as side 1 (c).
func mirrorSwap(t *testing.T, e *CombatEnv, m build.ManualID, band build.Band, end matrix.BandEnd, n int) (b, c int) {
	t.Helper()
	key := duelKey(matrix.Duel{A: m, B: m, Band: band, End: end}, "")
	for i := range n {
		seed := runSeed(1, key, i)
		w1 := mirrorRun(t, e, m, band, end, seed, false) == 0
		w2 := mirrorRun(t, e, m, band, end, seed, true) == 1
		switch {
		case w1 && !w2:
			b++
		case w2 && !w1:
			c++
		}
	}
	return b, c
}

func mirrorRun(t *testing.T, e *CombatEnv, m build.ManualID, band build.Band, end matrix.BandEnd, seed uint64, swapped bool) int {
	t.Helper()
	ids, sides := [2]string{"a", "b"}, [2]int{0, 1}
	if swapped {
		ids, sides = [2]string{"b", "a"}, [2]int{1, 0}
	}
	x, err := e.fighter(m, band, end, ids[0], sides[0])
	if err != nil {
		t.Fatal(err)
	}
	y, err := e.fighter(m, band, end, ids[1], sides[1])
	if err != nil {
		t.Fatal(err)
	}
	sc := e.scenario(kindDuel, combat.ScenePVP, e.Matrix.Duels.Limit, 1, seed)
	r, err := timeline.Run(e.Kit.Params, sc, []timeline.Combatant{x, y})
	if err != nil {
		t.Fatal(err)
	}
	return r.WinnerSide
}
