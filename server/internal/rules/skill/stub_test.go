package skill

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
		"Params.Validate":  func() error { return Params{}.Validate() },
		"ValidateContract": func() error { return ValidateContract(Params{}, Contract{SkillID: "s"}) },
		"ValidateBar":      func() error { return ValidateBar(Params{}, build.Loadout{}) },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
}
