package skill

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// P2-A09b: a refused bar says which rule it broke, the first one in slot
// order, as a typed *Violation that still wraps ErrInvalidBar.
func TestBarViolationKinds(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		name string
		lo   build.Loadout
		want Violation
	}{
		{"skill in a locked slot", loadout(1, "SHA", "", "QMJ-A1"), Violation{Kind: ViolationSlotLocked, Node: 2}},
		{"slot past the class's slots", loadout(5, "SHA", "QMJ-A1", "QMJ-A2", "QMJ-A3", ""), Violation{Kind: ViolationSlotLocked}},
		{"more skills than slots", loadout(1, "SHA", "QMJ-A1", "QMJ-A2"), Violation{Kind: ViolationSlotLocked, Node: 2}},
		{"unknown skill", loadout(3, "SHA", "XYZ-A1"), Violation{Kind: ViolationUnknownSkill, Skill: "XYZ-A1"}},
		{"other class", build.Loadout{Node: 3, Class: "ZYW", Manual: "SHA", SkillBar: []build.SkillID{"QMJ-A1"}},
			Violation{Kind: ViolationManualNotOfClass}},
		{"manual of another class", loadout(5, "XUE", "QMJ-A1"), Violation{Kind: ViolationManualNotOfClass}},
		{"basic attack", loadout(3, "SHA", "QMJ-A0"), Violation{Kind: ViolationBasicAttack, Skill: "QMJ-A0"}},
		{"skill locked", loadout(2, "SHA", "QMJ-A1", "QMJ-A3"), Violation{Kind: ViolationSkillLocked, Skill: "QMJ-A3", Node: 3}},
		{"duplicate", loadout(3, "SHA", "QMJ-A1", "", "QMJ-A1"), Violation{Kind: ViolationDuplicate, Skill: "QMJ-A1"}},
		{"finisher of the other manual", loadout(5, "SHA", "QMJ-A1", "QMJ-Q2"), Violation{Kind: ViolationFinisherWrongManual, Skill: "QMJ-Q2"}},
		{"two other-manual skills", loadout(5, "QING", "QMJ-S1", "QMJ-Q1", "QMJ-A1"), Violation{}},
		{"first in slot order", loadout(3, "SHA", "QMJ-A1", "QMJ-A1", "QMJ-A0"), Violation{Kind: ViolationDuplicate, Skill: "QMJ-A1"}},
	}
	for _, tc := range cases {
		err := ValidateSlots(p, tc.lo)
		if tc.want.Kind == 0 {
			if err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
			continue
		}
		var v *Violation
		if !errors.As(err, &v) || !errors.Is(err, ErrInvalidBar) {
			t.Errorf("%s: got %v, want a *Violation wrapping ErrInvalidBar", tc.name, err)
			continue
		}
		if v.Kind != tc.want.Kind || v.Skill != tc.want.Skill || v.Node != tc.want.Node {
			t.Errorf("%s: got %+v, want %+v", tc.name, *v, tc.want)
		}
	}
}

// The manual limits: the skill past the limit is reported.
func TestBarViolationManualLimits(t *testing.T) {
	p := testParams(t)
	p.CurrentManualMax = 1
	var v *Violation
	err := ValidateBar(p, loadout(5, "SHA", "QMJ-A1", "QMJ-S1", "QMJ-S2"))
	if !errors.As(err, &v) || v.Kind != ViolationCurrentManualLimit || v.Skill != "QMJ-S2" {
		t.Errorf("current-manual limit: %v", err)
	}
	p.CurrentManualMax = 2
	p.OtherManualShallowMax = 0
	err = ValidateBar(p, loadout(5, "SHA", "QMJ-A1", "QMJ-Q1"))
	if !errors.As(err, &v) || v.Kind != ViolationOtherManualLimit || v.Skill != "QMJ-Q1" {
		t.Errorf("other-manual limit: %v", err)
	}
}
