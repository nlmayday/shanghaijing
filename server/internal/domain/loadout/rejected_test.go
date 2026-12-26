package loadout

import (
	"errors"
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P2-A09b: every bar rule violation maps to its LoadoutViolation; the
// skill and node pass through.
func TestRejectionOfEveryViolationKind(t *testing.T) {
	cases := []struct {
		kind skill.ViolationKind
		want pb.LoadoutViolation
	}{
		{skill.ViolationSlotLocked, pb.LoadoutViolation_LOADOUT_VIOLATION_SLOT_LOCKED},
		{skill.ViolationManualNotOfClass, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED},
		{skill.ViolationUnknownSkill, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED},
		{skill.ViolationOtherClass, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED},
		{skill.ViolationBasicAttack, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED},
		{skill.ViolationSkillLocked, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_LOCKED},
		{skill.ViolationDuplicate, pb.LoadoutViolation_LOADOUT_VIOLATION_DUPLICATE},
		{skill.ViolationFinisherWrongManual, pb.LoadoutViolation_LOADOUT_VIOLATION_FINISHER_WRONG_MANUAL},
		{skill.ViolationCurrentManualLimit, pb.LoadoutViolation_LOADOUT_VIOLATION_CURRENT_MANUAL_LIMIT},
		{skill.ViolationOtherManualLimit, pb.LoadoutViolation_LOADOUT_VIOLATION_OTHER_MANUAL_LIMIT},
	}
	for _, tc := range cases {
		err := fmt.Errorf("wrapped: %w", &skill.Violation{Kind: tc.kind, Skill: "qmj_s1", Node: 3})
		r := rejection(err)
		if r.GetViolation() != tc.want || r.GetSkillId() != "qmj_s1" || r.GetNode() != 3 {
			t.Errorf("kind %d: %v, want %v", tc.kind, r, tc.want)
		}
	}
	if r := rejection(errors.New("other")); r != nil {
		t.Errorf("untyped error: %v", r)
	}
}
