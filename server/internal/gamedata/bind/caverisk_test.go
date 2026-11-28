package bind

import (
	"testing"
)

// The four cave risk tiers: wild-soul drop rate on death (08 §16,
// pk/scene_rules) and the lowest soul grade that qualifies (24 §5,
// pk/risk_collateral_rules.min_soul_quality).
func TestCaveSoulRisks(t *testing.T) {
	got, err := CaveSoulRisks(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []CaveSoulRisk{{"HUANG", 500, "fan"}, {"XUAN", 1000, "ling"}, {"DI", 1500, "bao"}, {"TIAN", 2500, "xian"}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("tier %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
