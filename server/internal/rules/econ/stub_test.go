package econ

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
)

// Valuer implements the interface pk declares (P0-S04); the assertion lives in
// a test so econ itself does not import pk.
var _ pk.QualifyingSoulValuer = Valuer{}

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	eq := build.EquipmentInstance{TemplateID: "t"}
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"Valuer.MinQualifyingSoulValuation": func() error {
			_, err := NewValuer(Params{}).MinQualifyingSoulValuation("g", "r")
			return err
		},
		"EquipmentMinValuation": func() error {
			_, err := EquipmentMinValuation(Params{}, eq)
			return err
		},
		"SoulMinValuation": func() error {
			_, err := SoulMinValuation(Params{}, build.SoulInstance{})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
}
