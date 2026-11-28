package combat

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// TestStepOrderFixed: 02_requirements/05 §4.4 has 17 steps in a fixed order.
func TestStepOrderFixed(t *testing.T) {
	steps := StepOrder()
	if len(steps) != 17 || steps[0] != StepLegality || steps[16] != StepDerived {
		t.Fatalf("unexpected step order %v", steps)
	}
	seen := map[Step]bool{}
	for _, s := range steps {
		if seen[s] {
			t.Fatalf("duplicate step %s", s)
		}
		seen[s] = true
	}
}

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	hit := HitInput{Scene: ScenePVE, Steps: StepOrder()}
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"ResolveHit": func() error {
			_, err := ResolveHit(Params{}, hit, contract.PlatformStreams{})
			return err
		},
		"ApplyDamage": func() error {
			_, err := ApplyDamage(Params{}, HitResult{}, TargetState{Shields: []Shield{{ID: "s"}}})
			return err
		},
		"ResolveHeal": func() error {
			_, _, err := ResolveHeal(Params{}, HealInput{Scene: ScenePVP}, RecoveryWindow{})
			return err
		},
		"ValidateTriggerGraph": func() error {
			return ValidateTriggerGraph(Params{}, []Trigger{{ID: "t"}})
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	_ = []SceneType{SceneVeinWar, SceneDuel, SceneCave}
	_ = DamageApplied{Raw: 1, Mitigated: 1, Shielded: 1, HPDamage: 1, Critical: true}
	_ = HealResult{Raw: 1, Effective: 1, Overheal: 1, BudgetClipped: 1}
	_ = OrderKey{}
}
