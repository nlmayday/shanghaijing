package band

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"Judge": func() error {
			_, err := Judge(Params{}, build.Loadout{})
			return err
		},
		"RulerLoadout": func() error {
			_, err := RulerLoadout(Params{}, "m", build.BandG1, 1)
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	_ = Result{Conditions: []Condition{{ID: "c", Met: true}}}
}
