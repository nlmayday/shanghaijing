package combat

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
)

// 02_requirements/04 §3 (P0-A08): the standard basic attack (A 100, DEF 60,
// K 100, crit 5% at 150%) expects 64.0625 in PVE and 57.66 in PVP.
func TestExpectedStandardBasicAttack(t *testing.T) {
	p := testParams(t)
	atk := snap(1, avgAttack(100, map[attr.StatID]int64{attr.StatCritChance: 500}))
	def := snap(2, map[attr.StatID]int64{attr.StatDef: 60})
	pve, err := ExpectedHit(p, atk, def, anchorsK(100), ScenePVE, 10000, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(pve-64.0625) > 1e-9 {
		t.Fatalf("PVE expectation %v, want 64.0625", pve)
	}
	pvp, _ := ExpectedHit(p, atk, def, anchorsK(100), ScenePVP, 10000, 0)
	if math.Abs(pvp-57.66) > 0.005 {
		t.Fatalf("PVP expectation %v, want 57.66", pvp)
	}
	if ttk := 2000 / pvp; math.Abs(ttk-34.69) > 0.005 {
		t.Fatalf("continuous TTK %v, want 34.69", ttk)
	}
	if _, err := ExpectedHit(p, atk, def, anchorsK(0), ScenePVE, 10000, 0); err == nil {
		t.Fatal("missing K accepted")
	}
	if _, err := ExpectedHit(p, atk, def, anchorsK(100), "NOPE", 10000, 0); err == nil {
		t.Fatal("unknown scene accepted")
	}
}
