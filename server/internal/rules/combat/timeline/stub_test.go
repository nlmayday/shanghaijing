package timeline

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	sc := Scenario{Kind: "dummy", Scene: combat.ScenePVE, Seed: 1}
	cs := []Combatant{{ID: "a", Policy: Policy{Kind: PolicyPriority}}}
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"Run": func() error {
			_, err := Run(Params{}, sc, cs)
			return err
		},
		"Metrics": func() error {
			_, err := Metrics(Params{}, Result{}, Result{}, "a")
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	_ = []EndReason{EndKill, EndTimeout}
	_ = Batch{Runs: []Result{{EndReason: EndTimeout}}}
	_ = PolicyFullRhythm
}
