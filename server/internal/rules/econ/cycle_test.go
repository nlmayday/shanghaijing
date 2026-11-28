package econ

import (
	"math"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge/forgetest"
)

func atof(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func expect(t *testing.T, kind string) [][]string {
	t.Helper()
	var out [][]string
	for _, r := range readRows(t, "testdata/cycle_expect.txt") {
		if r[0] == kind {
			out = append(out, r[1:])
		}
	}
	return out
}

// F_G takes the smaller of the material and spirit-stone constraints: 40
// per hour; the conservative value is 30 (master table §10).
func TestForgeFlow(t *testing.T) {
	p := loadCycleParams(t)
	exp, cons, err := ForgeFlow(p)
	if err != nil || exp != 40 || cons != 30 {
		t.Errorf("ForgeFlow = %d, %d, %v; want 40, 30", exp, cons, err)
	}
}

// Node 20 full set +0→+12: conservative material, expected material and
// spirit-stone hours; the bottleneck is spirit stone.
func TestNode20SetTimes(t *testing.T) {
	p := loadCycleParams(t)
	fp := forgetest.Load(t, "..")
	r, err := SetEnhanceTimes(p, fp, 20, 0, 12)
	if err != nil {
		t.Fatal(err)
	}
	w := expect(t, "set20")[0]
	got := []float64{r.MaterialConservativeHours, r.MaterialExpectedHours, r.StoneHours}
	for i, g := range got {
		if math.Abs(g-atof(t, w[i])) > 0.005 {
			t.Errorf("time %d = %.4f, want %s", i, g, w[i])
		}
	}
	if r.Bottleneck != w[3] || r.Materials != 1147 {
		t.Errorf("bottleneck %s materials %d", r.Bottleneck, r.Materials)
	}
}

// G1 P50 is a quarter of the realm stay clamped to 2–8 hours (master §11
// "G1 与境界停留时间"); G2 and G3 targets follow master §5.
func TestGraduationTargets(t *testing.T) {
	p := loadCycleParams(t)
	for _, w := range expect(t, "g1") {
		got, err := G1P50(p, build.RealmID(w[0]))
		if err != nil || got != atoi(t, w[1]) {
			t.Errorf("G1 P50 %s = %d, %v; want %s", w[0], got, err, w[1])
		}
	}
	targets, err := GraduationTargets(p)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[build.Band]bool{}
	for _, tg := range targets {
		seen[tg.Band] = true
		if tg.P90 != 2*tg.P50 {
			t.Errorf("%s %s P90 %d != 2×P50 %d", tg.Band, tg.Realm, tg.P90, tg.P50)
		}
		if tg.Band == build.BandG2 && tg.P50 != 30000 || tg.Band == build.BandG3 && tg.P50 != 120000 {
			t.Errorf("target %+v", tg)
		}
	}
	if !seen[build.BandG1] || !seen[build.BandG2] || !seen[build.BandG3] || len(targets) != 7 {
		t.Errorf("targets %+v", targets)
	}
}

// Enhancement share of the five audit rows matches 22 §2.1.1, the P90 check
// uses the conservative flow, and every row is inside the red line (CBT-B07).
func TestEnhanceShare(t *testing.T) {
	p := loadCycleParams(t)
	fp := forgetest.Load(t, "..")
	for _, w := range expect(t, "share") {
		node := build.Node(atoi(t, w[1]))
		r, err := EnhanceShare(p, fp, build.Band(w[0]), node)
		if err != nil {
			t.Fatal(err)
		}
		if r.Materials != atoi(t, w[2]) {
			t.Errorf("%s node %d materials %d, want %s", w[0], node, r.Materials, w[2])
		}
		if math.Abs(r.P50Share*100-atof(t, w[3])) > 0.05 || math.Abs(r.P90ConservativeShare*100-atof(t, w[4])) > 0.05 {
			t.Errorf("%s node %d shares %.4f / %.4f, want %s%% / %s%%", w[0], node, r.P50Share, r.P90ConservativeShare, w[3], w[4])
		}
		if !r.Within {
			t.Errorf("%s node %d outside the red line: %+v", w[0], node, r)
		}
	}
	if _, err := EnhanceShare(p, fp, build.BandG2, 5); err == nil {
		t.Error("an unaudited band/node accepted")
	}
}

// Supply: hours to a 90% chance of at least one piece (23 §7.2).
func TestSupplyHours(t *testing.T) {
	p := loadCycleParams(t)
	s, err := SupplyHours(p)
	if err != nil {
		t.Fatal(err)
	}
	w := expect(t, "supply")[0]
	got := []float64{s.ClassWeapon, s.Slot, s.BaoSlot, s.BaoClassWeapon}
	for i, g := range got {
		want := atof(t, w[i])
		if math.Abs(g-want) > 0.01*want {
			t.Errorf("supply %d = %.3f, want about %s", i, g, w[i])
		}
	}
	rates, _ := SupplyRates(p)
	if math.Abs(rates.ClassWeapon-0.09375) > 1e-12 || math.Abs(rates.All-3) > 1e-12 {
		t.Errorf("rates %+v", rates)
	}
}
