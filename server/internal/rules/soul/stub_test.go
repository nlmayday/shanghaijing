package soul

import "testing"

func TestGenStepsOrdered(t *testing.T) {
	if GenStepGrade >= GenStepFirstAfterGrade {
		t.Fatal("grade step must precede the steps soul.Generate uses")
	}
}
