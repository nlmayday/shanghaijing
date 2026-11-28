package check

import "testing"

// DEC-2026-091: area skills must give max_targets.

func maxTargetsFixture(t *testing.T, shape string, targets any) *fixture {
	f := newFixture(t).use("skill/skills")
	r := f.row("skill/skills", 0)
	r["shape"], r["max_targets"] = shape, targets
	return f
}

func TestAreaSkillWithoutMaxTargetsBlocks(t *testing.T) {
	for _, shape := range []string{"CIRCLE", "SECTOR", "RECT"} {
		f := maxTargetsFixture(t, shape, nil)
		mustFail(t, f.run(ExtraMaxTargets), ExtraMaxTargets, "max_targets", shape)
	}
}

func TestAreaSkillWithMaxTargetsPasses(t *testing.T) {
	if fs := maxTargetsFixture(t, "CIRCLE", int64(5)).run(ExtraMaxTargets); len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
}

func TestSingleTargetSkillMayLeaveMaxTargetsEmpty(t *testing.T) {
	for _, shape := range []string{"SINGLE", "NONE"} {
		if fs := maxTargetsFixture(t, shape, nil).run(ExtraMaxTargets); len(fs) != 0 {
			t.Fatalf("%s: unexpected findings:\n%s", shape, findingsText(fs))
		}
	}
}
