package realm

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"Anchors": func() error {
			_, err := Anchors(Params{}, 1)
			return err
		},
		"RealmOf": func() error {
			_, err := RealmOf(Params{}, 1)
			return err
		},
		"RealmMultiplier": func() error {
			_, err := RealmMultiplier(Params{}, "r")
			return err
		},
		"NakedSources": func() error {
			_, err := NakedSources(Params{}, 1, "c")
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
}
