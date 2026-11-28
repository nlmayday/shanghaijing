package econ

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ/arb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge/forgetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// loadCycleParams is loadParams plus testdata/cycle.txt.
func loadCycleParams(t *testing.T) Params {
	t.Helper()
	p := loadParams(t)
	c := CycleParams{Stays: map[build.RealmID]int64{}, Redlines: map[build.Band]Redline{}}
	ints := map[string]*int64{"material_expected_per_hour": &c.MaterialExpected, "material_conservative_per_hour": &c.MaterialConservative,
		"stone_budget_per_hour": &c.StoneBudget, "stone_per_material": &c.StonePerMaterial, "g1_min_mh": &c.G1Min, "g1_max_mh": &c.G1Max, "p90_factor": &c.P90Factor,
		"kills_per_hour": &c.KillsPerHour, "slot_count": &c.SlotCount, "class_count": &c.ClassCount}
	bps := map[string]*num.BPS{"enhance_stone_share_bps": &c.EnhanceStoneShare, "g1_stay_share_bps": &c.G1StayShare,
		"equip_draw_bps": &c.EquipDraw, "bao_share_bps": &c.BaoShare, "target_probability_bps": &c.TargetProbability}
	for _, r := range readRows(t, "testdata/cycle.txt") {
		if dst, ok := ints[r[0]]; ok {
			*dst = atoi(t, r[1])
			continue
		}
		if dst, ok := bps[r[0]]; ok {
			*dst = num.BPS(atoi(t, r[1]))
			continue
		}
		switch r[0] {
		case "stay":
			c.Stays[build.RealmID(r[1])] = atoi(t, r[2])
		case "target":
			c.Targets = append(c.Targets, BandTarget{Band: build.Band(r[1]), From: build.RealmID(r[2]), P50: atoi(t, r[3])})
		case "redline":
			c.Redlines[build.Band(r[1])] = Redline{Min: num.BPS(atoi(t, r[2])), Max: num.BPS(atoi(t, r[3]))}
		case "audit":
			c.Audits = append(c.Audits, Audit{Band: build.Band(r[1]), Node: build.Node(atoi(t, r[2])),
				From: int(atoi(t, r[3])), To: int(atoi(t, r[4])), InheritNode: build.Node(atoi(t, r[5])), InheritLevel: int(atoi(t, r[6]))})
		default:
			t.Fatalf("cycle.txt: unknown key %s", r[0])
		}
	}
	p.Cycle = c
	return p
}

// The arbitrage graph built from the forge cost functions and the real
// vendor price has no positive cycle (ECO-B01 production part).
func TestArbitrageWithVendorPrice(t *testing.T) {
	p := loadCycleParams(t)
	fp := forgetest.Load(t, "..")
	vendor := func(w num.BPS, q num.RatioFP, realm build.RealmID) (int64, error) { return VendorPrice(p, w, q, realm) }
	g, err := arb.Build(fp, vendor)
	if err != nil {
		t.Fatal(err)
	}
	if c, found := arb.FindPositiveCycle(g); found {
		t.Fatalf("positive cycle: %s", arb.FormatCycle(c))
	}
}
