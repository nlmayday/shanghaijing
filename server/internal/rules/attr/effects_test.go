package attr

import (
	"errors"
	"testing"
)

func effectParams() Params {
	return Params{FormulaVersion: "f1", CapVersion: "c1", Caps: []StatCap{
		{Stat: StatDamageReduction, Basis: CapAbsolute, Permanent: 2000, Combat: 4000},
	}}
}

func stat2(t *testing.T, s Snapshot, id StatID) int64 {
	t.Helper()
	v, _ := s.Get(id)
	return v
}

// Architecture rule D3 way 1, §3 provider "effect" (DEC-2026-089): an
// effect's combat source re-enters the aggregation of the entity's own
// sources, so it is capped by the combat cap on top of the capped permanent
// layer, conditional sources keep folding, and removing it restores the
// snapshot exactly.
func TestWithCombatSourcesReaggregates(t *testing.T) {
	p := effectParams()
	base := []Source{
		{ID: "body", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Raw: 1000},
		{ID: "armor", Stat: StatDamageReduction, Kind: KindFixed, Layer: LayerPermanent, Raw: 1500},
		{ID: "pve", Stat: StatDamageBonus, Kind: KindFixed, Layer: LayerPermanent, Raw: 500, Conditions: []ConditionTag{"PVE"}},
	}
	agg, err := Aggregate(p, LayerCombat, base, Context{PanelVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	guard := Source{ID: "guard@a", Group: "guard", Stat: StatDamageReduction, Kind: KindFixed, Layer: LayerCombat, Raw: 2500}
	got, err := WithCombatSources(p, agg.Snapshot, []Source{guard}, Context{Conditions: []ConditionTag{"PVE"}})
	if err != nil {
		t.Fatal(err)
	}
	if v := stat2(t, got, StatDamageReduction); v != 4000 {
		t.Errorf("damage reduction %d, want 1500 + 2500 capped at the combat cap 4000", v)
	}
	if v := stat2(t, got, StatDamageBonus); v != 500 {
		t.Errorf("damage bonus %d, want the PVE source folded (500)", v)
	}
	if v := stat2(t, got, StatHPMax); v != 1000 {
		t.Errorf("HP %d, want 1000 untouched", v)
	}
	small := guard
	small.Raw = 1000
	got, _ = WithCombatSources(p, agg.Snapshot, []Source{small}, Context{})
	if v := stat2(t, got, StatDamageReduction); v != 2500 {
		t.Errorf("damage reduction %d, want 1500 + 1000", v)
	}
	back, _ := WithCombatSources(p, agg.Snapshot, nil, Context{})
	if back.Values != agg.Snapshot.Values {
		t.Errorf("no effect sources: %v, want the original snapshot %v", back.Values, agg.Snapshot.Values)
	}
	if _, err := WithCombatSources(p, agg.Snapshot, []Source{{ID: "perm", Stat: StatDef, Kind: KindFixed, Layer: LayerPermanent, Raw: 1}}, Context{}); !errors.Is(err, ErrInvalidSource) {
		t.Errorf("a permanent effect source: %v, want ErrInvalidSource", err)
	}
}

// A snapshot without aggregation state (a bare panel, e.g. a monster built
// from its stat model) takes its values as the permanent layer; effect
// sources add on top through the same formula, uncapped because the bare
// panel carries no cap table.
func TestWithCombatSourcesBarePanel(t *testing.T) {
	var s Snapshot
	i, _ := StatMoveSpeed.Index()
	j, _ := StatAntiHeal.Index()
	s.Values[i], s.Values[j] = 5000, 0
	slow := Source{ID: "slow@a", Group: "slow", Stat: StatMoveSpeed, Kind: KindRatio, Layer: LayerCombat, Raw: -3000}
	anti := Source{ID: "anti@a", Group: "anti", Stat: StatAntiHeal, Kind: KindFixed, Layer: LayerCombat, Raw: 3500}
	got, err := WithCombatSources(effectParams(), s, []Source{slow, anti}, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if v := stat2(t, got, StatMoveSpeed); v != 3500 {
		t.Errorf("move speed %d, want 5000 × (1 − 30%%) = 3500", v)
	}
	if v := stat2(t, got, StatAntiHeal); v != 3500 {
		t.Errorf("anti-heal %d, want 3500", v)
	}
}
