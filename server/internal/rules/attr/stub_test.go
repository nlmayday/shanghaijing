package attr

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// TestStatDictionaryComplete: 02_requirements/05 §2.1 lists 31 stats.
func TestStatDictionaryComplete(t *testing.T) {
	stats := AllStats()
	if len(stats) != 31 {
		t.Fatalf("got %d stats, want 31", len(stats))
	}
	seen := map[StatID]bool{}
	for _, s := range stats {
		if s == "" || seen[s] {
			t.Fatalf("empty or duplicate stat %q", s)
		}
		seen[s] = true
	}
}

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	src := Source{ID: "s", Group: "g", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Conditions: []ConditionTag{"c"}, Raw: 1}
	ctx := Context{Anchors: NodeAnchors{Node: 1}, Conditions: []ConditionTag{"c"}}
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"Aggregate": func() error {
			_, err := Aggregate(Params{}, LayerCombat, []Source{src}, ctx)
			return err
		},
		"SampleAttack": func() error {
			_, err := SampleAttack(Params{}, Snapshot{}, rng.NewCombat(1, 1, "atk"))
			return err
		},
		"ApplyConditions": func() error {
			_, err := ApplyConditions(Params{}, Snapshot{}, ctx)
			return err
		},
		"Collect": func() error {
			_, err := Collect([]SourceProvider{fakeProvider{}})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	_ = StatValue{Sources: []SourceDetail{{SourceID: "s", Group: "g", CapVersion: "v"}}}
	_ = []ValueKind{KindRatio, KindIndependentMultiplier}
}
