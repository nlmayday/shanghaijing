package sim

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
)

// e05Lines are the bound DEC-2026-105 lines (COMBAT-MATRIX-V1 b05.*).
func e05Lines(e *CombatEnv) bind.B05Lines { return e.Ruler.B05 }

func g1Mid(a, b build.ManualID) B05Options {
	return B05Options{Bands: []build.Band{"G1"}, Ends: []matrix.BandEnd{endMid}, Pairs: [][2]build.ManualID{{a, b}},
		Openings: []Opening{OpeningNear}, Terrains: []Terrain{TerrainOpen}, SameBand: true}
}

// The fixed strategy from a near start on open ground is the P0 duel: the
// B05 grid's fixed row equals shj-sim duel's row for the same pair and
// games byte for byte; the high-level row of the same cell runs through
// the positional kernel (its replay carries the variant).
func TestB05FixedNearOpenIsTheP0Duel(t *testing.T) {
	e := formalCombat(t)
	o := CombatOptions{Seed: 1, Seeds: 3}
	r, err := B05(e, o, g1Mid("qmj_sha", "bcd_du"))
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "同档对局")
	if len(s.Rows) != 2 {
		t.Fatalf("%d rows, want fixed and high", len(s.Rows))
	}
	d := matrix.Duel{Band: "G1", End: endMid, A: "qmj_sha", B: "bcd_du", Class: matrix.Classify(e.Matrix, "qmj_sha", "bcd_du")}
	p0, err := DuelOne(e, d, CombatOptions{Seed: 1, Seeds: 2 * o.Seeds})
	if err != nil {
		t.Fatal(err)
	}
	strat, rate, rep := col(t, s, "strategy"), col(t, s, "a_win_rate"), col(t, s, "replay")
	for _, row := range s.Rows {
		switch row[strat] {
		case string(StrategyFixed):
			if want := p0.row(); row[rate] != want[5] || !strings.HasPrefix(row[rep], "duel:G1/MID/qmj_sha/bcd_du/") {
				t.Errorf("fixed row %v, P0 duel row %v", row, want)
			}
		case string(StrategyHigh):
			if !strings.HasPrefix(row[rep], "duel:v.near.0.open.high./") {
				t.Errorf("high replay %q", row[rep])
			}
		}
	}
	again, _ := B05(e, o, g1Mid("qmj_sha", "bcd_du"))
	a, _ := r.JSON()
	b, _ := again.JSON()
	if string(a) != string(b) {
		t.Error("same seed, different B05 report")
	}
}

// Cross-tier duels G2→G1 and G3→G1: the higher tier is A, each side half
// the games; the report gives its win rate and both one-way kill times and
// never applies 35%–65% (DEC-2026-105⑤).
func TestB05CrossTier(t *testing.T) {
	e := formalCombat(t)
	opt := g1Mid("qmj_sha", "qmj_sha")
	opt.CrossTier, opt.SameBand = true, false
	r, err := B05(e, CombatOptions{Seed: 1, Seeds: 2}, opt)
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "跨档对局")
	var tiers []string
	for _, row := range s.Rows {
		tiers = append(tiers, row[col(t, s, "tiers")])
		if row[col(t, s, "high_win_rate")] == "" || row[col(t, s, "ttk_high_low_p50_s")] == "" || row[col(t, s, "ttk_low_high_p90_s")] == "" {
			t.Errorf("row %v misses a column", row)
		}
	}
	if !slices.Contains(tiers, "G2>G1") || !slices.Contains(tiers, "G3>G1") {
		t.Errorf("tiers %v", tiers)
	}
	if slices.Contains(s.Columns, "verdict") {
		t.Error("cross-tier rows judged against 35%–65%")
	}
}

// The DEC-2026-105 judgement: a fixed rate outside 35%–65% that the
// high-level strategy brings back is a soft-counter candidate; one it does
// not bring back is an imbalance; any rate outside 25%–75% is over the hard
// limit; a manual in more than two candidates (as either side) needs its
// role adjusted.
func TestB05Judgement(t *testing.T) {
	cell := func(a, b build.ManualID, terrain Terrain, fixed, high float64) b05Cell {
		return b05Cell{Band: "G1", End: endMid, A: a, B: b, Opening: OpeningFar, Terrain: terrain, Rate: [2]float64{fixed, high}}
	}
	cases := []struct {
		c    b05Cell
		want string
	}{
		{cell("x", "y", TerrainOpen, 0.50, 0.70), judgeImbalance},
		{cell("x", "y", TerrainOpen, 0.70, 0.60), judgeSoft},
		{cell("x", "y", TerrainOpen, 0.70, 0.66), judgeImbalance},
		{cell("x", "y", TerrainOpen, 0.80, 0.60), judgeHard},
		{cell("x", "y", TerrainOpen, 0.60, 0.20), judgeHard},
		{cell("x", "y", TerrainOpen, 0.40, 0.55), judgePass},
	}
	lines := e05Lines(formalCombat(t))
	for _, c := range cases {
		if got := c.c.judge(lines); got != c.want {
			t.Errorf("fixed %.2f high %.2f: %s, want %s", c.c.Rate[0], c.c.Rate[1], got, c.want)
		}
	}
	cells := []b05Cell{cell("x", "y", TerrainOpen, 0.7, 0.6), cell("x", "z", TerrainOpen, 0.3, 0.5), cell("w", "x", TerrainObstacle, 0.7, 0.6),
		cell("v", "u", TerrainOpen, 0.7, 0.6)}
	if got := overLimit(cells, lines); !slices.Equal(got, []build.ManualID{"x"}) {
		t.Errorf("manuals over two candidates %v, want [x]", got)
	}
	// DEC-2026-154③: one pair under several terrains is one exception (the
	// terrains are its evidence): v and u in three terrains stay at 1.
	more := append(cells, cell("v", "u", TerrainObstacle, 0.7, 0.6), cell("v", "u", TerrainObjective, 0.7, 0.6), cell("x", "y", TerrainObstacle, 0.7, 0.6))
	if n := softCounts(more, lines); n["v"] != 1 || n["u"] != 1 || n["x"] != 3 {
		t.Errorf("soft counts %v, want v 1, u 1, x 3", n)
	}
}
