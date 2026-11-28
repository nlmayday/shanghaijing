package attr

import "testing"

type failingProvider struct{}

func (failingProvider) ProviderKey() ProviderKey { return ProviderKey{Kind: ProviderSoul, ID: "bad"} }
func (failingProvider) AppendSources([]Source) ([]Source, error) {
	return nil, ErrInvalidSource
}

func TestCollectPropagatesProviderError(t *testing.T) {
	if _, err := Collect([]SourceProvider{failingProvider{}}); err == nil {
		t.Fatal("provider error swallowed")
	}
}

func TestApplyConditionsNeedsAggregationState(t *testing.T) {
	p := testParams(t)
	s := Snapshot{Conditional: []Source{{ID: "c", Stat: StatDef, Kind: KindFixed, Layer: LayerPermanent, Conditions: []ConditionTag{"X"}, Raw: 1}}}
	if _, err := ApplyConditions(p, s, Context{}); err == nil {
		t.Fatal("hand-built snapshot with conditional sources accepted")
	}
	plain := Snapshot{PanelVersion: 2}
	if got, err := ApplyConditions(p, plain, Context{}); err != nil || got.PanelVersion != 2 {
		t.Fatalf("snapshot without conditional sources: %v %v", got, err)
	}
}

// §3.1 in the combat layer: combat ratios join the same ordinary group and
// authorised multipliers of the same group add before multiplying.
func TestCombatLayerMergesGroups(t *testing.T) {
	p := testParams(t)
	src := []Source{
		{ID: "base", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Raw: 1000},
		{ID: "perm.pct", Group: "hp_pct", Stat: StatHPMax, Kind: KindRatio, Layer: LayerPermanent, Raw: 1000},
		{ID: "buff.pct", Group: "hp_pct", Stat: StatHPMax, Kind: KindRatio, Layer: LayerCombat, Raw: 1000},
		{ID: "perm.m", Group: "mult.authorised", Stat: StatHPMax, Kind: KindIndependentMultiplier, Layer: LayerPermanent, Raw: 500},
		{ID: "buff.m", Group: "mult.authorised", Stat: StatHPMax, Kind: KindIndependentMultiplier, Layer: LayerCombat, Raw: 500},
		{ID: "buff.m2", Group: "mult.second", Stat: StatHPMax, Kind: KindIndependentMultiplier, Layer: LayerCombat, Raw: 1000},
	}
	perm, err := Aggregate(p, LayerPermanent, src, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, perm, StatHPMax); v != 1155 { // 1000 × 1.1 × 1.05
		t.Fatalf("permanent HP_MAX = %d, want 1155", v)
	}
	comb, err := Aggregate(p, LayerCombat, src, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, comb, StatHPMax); v != 1452 { // 1000 × 1.2 × 1.1 × 1.1
		t.Fatalf("combat HP_MAX = %d, want 1452", v)
	}
	if n := len(perm.Panel.Stats[StatHPMax].Sources); n != 3 {
		t.Fatalf("permanent panel lists %d sources, want only the 3 permanent ones", n)
	}
}
