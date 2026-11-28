package build

import "testing"

func TestMetricsCoverSixIndicators(t *testing.T) {
	ms := AllMetrics()
	if len(ms) != 6 {
		t.Fatalf("got %d metrics, want the six of 02_requirements/23 §4.1", len(ms))
	}
	seen := map[Metric]bool{}
	for _, m := range ms {
		if seen[m] {
			t.Fatalf("duplicate metric %s", m)
		}
		seen[m] = true
	}
}

func TestBandsAreFour(t *testing.T) {
	if got := len(AllBands()); got != 4 {
		t.Fatalf("got %d bands, want G0–G3", got)
	}
}

// The contract types must hold every field the docs list; constructing them
// with all fields set keeps the field set from shrinking silently.
func TestContractTypesCompile(t *testing.T) {
	eq := EquipmentInstance{Affixes: []Affix{{AffixID: "a", Tier: 1, Value: 1}}, EnhanceBatches: []EnhanceBatch{{MaterialID: "m", Qty: 1, Bound: true, SpiritStone: 1}}}
	so := SoulInstance{SpeciesID: "s"}
	lo := Loadout{Node: 1, Class: "c", Manual: "m", Equipment: []EquipmentInstance{eq}, Souls: []SoulInstance{so}, SkillBar: []SkillID{"k"}}
	mv := MetricVector{PVE: MetricSet{DPS60: 1}, PVP: MetricSet{Burst3: 1}}
	src := SourceInfo{Type: "t", Class: SourceClassNatural}
	if len(lo.Equipment) != 1 || mv.PVE.DPS60 != 1 || src.Class != "NATURAL" {
		t.Fatal("unexpected values")
	}
}
