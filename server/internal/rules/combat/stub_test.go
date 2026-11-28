package combat

import (
	"testing"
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
