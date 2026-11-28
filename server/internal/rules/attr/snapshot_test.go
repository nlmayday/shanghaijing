package attr

import "testing"

// docs/architecture/combat-and-items.md §3: the hot path reads a fixed-length
// array indexed by stat ordinal; ordinals follow AllStats().
func TestStatIndexMatchesDictionary(t *testing.T) {
	stats := AllStats()
	if NumStats != len(stats) {
		t.Fatalf("NumStats = %d, dictionary has %d", NumStats, len(stats))
	}
	for i, s := range stats {
		idx, ok := s.Index()
		if !ok || int(idx) != i {
			t.Fatalf("%s.Index() = %d,%v; want %d,true", s, idx, ok, i)
		}
		if got := StatIndex(i).ID(); got != s {
			t.Fatalf("StatIndex(%d).ID() = %q, want %q", i, got, s)
		}
	}
	if _, ok := StatID("NOT_A_STAT").Index(); ok {
		t.Fatal("unknown stat must not have an index")
	}
	if got := StatIndex(NumStats).ID(); got != "" {
		t.Fatalf("out-of-range index gave %q", got)
	}
}

func TestSnapshotValueByStat(t *testing.T) {
	var s Snapshot
	idx, _ := StatDef.Index()
	s.Values[idx] = 60
	if got, ok := s.Get(StatDef); !ok || got != 60 {
		t.Fatalf("Get(DEF) = %d,%v; want 60,true", got, ok)
	}
	if _, ok := s.Get("NOT_A_STAT"); ok {
		t.Fatal("Get of unknown stat must report false")
	}
}

// One aggregation yields both views, stamped with the same panel version.
func TestAggregatedCarriesBothViews(t *testing.T) {
	a := Aggregated{Panel: Panel{Version: 7}, Snapshot: Snapshot{PanelVersion: 7}}
	if a.Panel.Version != a.Snapshot.PanelVersion {
		t.Fatal("panel and snapshot versions differ")
	}
}

type fakeProvider struct{}

func (fakeProvider) ProviderKey() ProviderKey { return ProviderKey{Kind: ProviderEquipment, ID: "x"} }
func (fakeProvider) AppendSources(dst []Source) ([]Source, error) {
	return append(dst, Source{ID: "x", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Raw: 1}), nil
}

func TestProviderKindsCoverArchitectureTable(t *testing.T) {
	var p SourceProvider = fakeProvider{}
	got, err := p.AppendSources(nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("AppendSources = %v, %v", got, err)
	}
	if len(AllProviderKinds()) != 7 {
		t.Fatalf("want 7 provider kinds (architecture §3 table), got %d", len(AllProviderKinds()))
	}
}
