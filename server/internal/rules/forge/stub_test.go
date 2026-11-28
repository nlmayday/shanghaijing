package forge

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	inst := build.EquipmentInstance{TemplateID: "t"}
	streams := contract.PlatformStreams{}
	calls := map[string]func() error{
		"Inherit": func() error {
			_, err := Inherit(Params{}, InheritInput{Source: inst, Target: inst})
			return err
		},
		"Reforge": func() error {
			_, err := Reforge(Params{}, item.Params{}, ReforgeInput{Target: inst, Sacrifice: inst}, streams)
			return err
		},
		"Craft": func() error {
			_, err := Craft(Params{}, item.Params{}, CraftInput{Inputs: []build.EquipmentInstance{inst}}, streams)
			return err
		},
		"Salvage": func() error {
			_, err := Salvage(Params{}, SalvageInput{Target: inst})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	_ = []ProcessType{ProcessEnhance, ProcessInherit, ProcessReforge, ProcessCraft, ProcessSalvage}
	_ = ProcessResult{Costs: Costs{Materials: []MaterialAmount{{Material: "m"}}}}
}
