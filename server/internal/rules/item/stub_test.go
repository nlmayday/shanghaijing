package item

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

func TestGenStepsOrdered(t *testing.T) {
	if GenStepGrade >= GenStepFirstAfterGrade {
		t.Fatal("grade step must precede the steps item.Generate uses")
	}
}

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	req := GenerateRequest{GenEventID: 1, Template: "t", Grade: "g", AptitudeScheme: "natural"}
	inst := build.EquipmentInstance{TemplateID: "t"}
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"Generate": func() error {
			_, err := Generate(Params{}, req, contract.PlatformStreams{})
			return err
		},
		"InstanceSources": func() error {
			_, err := InstanceSources(Params{}, inst, 0)
			return err
		},
		"SetEffects": func() error {
			_, err := SetEffects(Params{}, []build.EquipmentInstance{inst})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	_ = GenerateResult{Budget: BudgetRecheck{}}
	_ = SetEffectResult{Active: []ActiveSet{{SetID: "s"}}}
}
