package pk

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// fixedValuer is the test stub P0-A12 will use in place of econ.
type fixedValuer struct{ v int64 }

func (f fixedValuer) MinQualifyingSoulValuation(build.Grade, build.RealmID) (int64, error) {
	return f.v, nil
}

var _ QualifyingSoulValuer = fixedValuer{}

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"QuoteCollateral": func() error {
			_, err := QuoteCollateral(Params{}, "cave", fixedValuer{v: 1})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
}
