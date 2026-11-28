package soul

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

func TestGenStepsOrdered(t *testing.T) {
	if GenStepGrade >= GenStepFirstAfterGrade {
		t.Fatal("grade step must precede the steps soul.Generate uses")
	}
}

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	inst := build.SoulInstance{SpeciesID: "s"}
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"Generate": func() error {
			_, err := Generate(Params{}, GenerateRequest{GenEventID: 1, Species: "s"}, contract.PlatformStreams{})
			return err
		},
		"PassiveSources": func() error {
			_, err := PassiveSources(Params{}, inst, attr.NodeAnchors{Node: 1})
			return err
		},
		"AbilityContract": func() error {
			_, err := AbilityContract(Params{}, inst)
			return err
		},
		"Triggers": func() error {
			_, err := Triggers(Params{}, inst)
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	_ = GenerateResult{}
}
