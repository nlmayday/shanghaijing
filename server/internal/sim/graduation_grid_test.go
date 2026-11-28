package sim

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// P0-D14 parameter grid after DEC-2026-095: real set piece floor × the
// elite-and-above set replacement rate, analysis only.

// The 23 §7.4 path ranges come from source_contribution_target.
func TestGridSourceTargetsRead(t *testing.T) {
	ci := condInput(t, 10)
	want := map[build.Band]map[string][2]float64{
		build.BandG2: {"FIELD": {0.10, 0.25}, "CAVE_ELITE_REGION_BOSS": {0.35, 0.50}, "RAID_WORLD_EVENT": {0.10, 0.20}, "TRADE_CRAFT": {0.15, 0.30}},
		build.BandG3: {"FIELD": {0, 0.10}, "CAVE_ELITE_REGION_BOSS": {0.30, 0.45}, "RAID_WORLD_EVENT": {0.25, 0.40}, "TRADE_CRAFT": {0.10, 0.25}},
	}
	for b, paths := range want {
		for p, r := range paths {
			if got := ci.Grad.Cond.SourceTargets[b][p]; math.Abs(got[0]-r[0]) > 1e-9 || math.Abs(got[1]-r[1]) > 1e-9 {
				t.Errorf("%s %s range %v, want %v", b, p, got, r)
			}
		}
	}
}

// The deviation sums the points each path lies outside its range; the
// DEC-2026-095 G2 shares (10.8, 77.4, 0, 11.7) give 0 + 27.4 + 10 + 3.3.
func TestGridSourceDeviation(t *testing.T) {
	tg := map[string][2]float64{"FIELD": {0.10, 0.25}, "CAVE_ELITE_REGION_BOSS": {0.35, 0.50}, "RAID_WORLD_EVENT": {0.10, 0.20}, "TRADE_CRAFT": {0.15, 0.30}}
	shares := map[string]float64{"FIELD": 0.108, "CAVE_ELITE_REGION_BOSS": 0.774, "TRADE_CRAFT": 0.117}
	if got := sourceDeviation(shares, tg); math.Abs(got-40.7) > 1e-9 {
		t.Errorf("deviation %.4f points, want 40.7", got)
	}
}

// Graduation sources map onto the four 23 §7.4 paths; teaching has none.
func TestGridPathShares(t *testing.T) {
	got := pathShares(map[string]float64{"field": 0.1, "elite": 0.2, "cave": 0.3, "region_boss": 0.1, "raid_boss": 0.15, "trade": 0.1, "teaching": 0.05})
	want := map[string]float64{"FIELD": 0.1, "CAVE_ELITE_REGION_BOSS": 0.6, "RAID_WORLD_EVENT": 0.15, "TRADE_CRAFT": 0.1}
	for p, w := range want {
		if math.Abs(got[p]-w) > 1e-9 {
			t.Errorf("%s share %.4f, want %.4f", p, got[p], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("paths %v, want only %v", got, want)
	}
}

// A grid variant sets the band's real set floor and the replacement rate
// on copies; the input it was copied from keeps its values.
func TestGridVariantApplies(t *testing.T) {
	ci := condInput(t, 10)
	c, sc := gridCopy(ci)
	gridVariant(2, 2000).apply(&c, &sc, build.BandG2)
	bd, err := c.Grad.band(build.BandG2)
	if err != nil {
		t.Fatal(err)
	}
	if bd.MinTrueSet != 2 || sc.SetChanceBPS != 2000 {
		t.Errorf("variant gave min_true %d, set chance %d; want 2, 2000", bd.MinTrueSet, sc.SetChanceBPS)
	}
	if orig, _ := ci.Grad.band(build.BandG2); orig.MinTrueSet != 1 {
		t.Errorf("original band changed to min_true %d", orig.MinTrueSet)
	}
}

// A unique is rolled only when the set roll missed, so the hourly unique
// supply scales with 1 − set chance: 30% gives 0.7 / 0.9 of 10%.
func TestGridUniqueSupplyScales(t *testing.T) {
	ci := condInput(t, 10)
	rate := func(bps int64) float64 {
		sc := BaseGradScenario()
		sc.TradeBPS, sc.SetChanceBPS = 0, bps
		cw, err := newCondWorldBand(ci, sc, build.BandG3)
		if err != nil {
			t.Fatal(err)
		}
		return cw.uniquePerHour()
	}
	base, hi := rate(1000), rate(3000)
	if base <= 0 {
		t.Fatalf("no unique supply at 10%%")
	}
	if got := hi / base; math.Abs(got-0.7/0.9) > 1e-9 {
		t.Errorf("unique supply ratio %.6f, want %.6f", got, 0.7/0.9)
	}
}
