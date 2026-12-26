package skill

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// The bar of a character with no saved loadout (ISS-351): the longest
// prefix of the class's skills unlocked at the node, in skill table order,
// that the bar rules accept. The world fills it on entering and the
// loadout domain starts from it, so a switch fits what the player sees.
func TestDefaultBar(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		name   string
		class  build.ClassID
		manual build.ManualID
		node   build.Node
		want   []build.SkillID
	}{
		{"node 1: one slot", "QMJ", "SHA", 1, ids("QMJ-A1")},
		{"node 2: two core skills", "QMJ", "SHA", 2, ids("QMJ-A1", "QMJ-A2")},
		{"node 4: three slots, core skills first", "QMJ", "SHA", 4, ids("QMJ-A1", "QMJ-A2", "QMJ-A3")},
		{"the other manual gives the same", "QMJ", "QING", 4, ids("QMJ-A1", "QMJ-A2", "QMJ-A3")},
		{"node 9", "QMJ", "SHA", 9, ids("QMJ-A1", "QMJ-A2", "QMJ-A3")},
		{"no skills of the class", "NOPE", "SHA", 5, nil},
	}
	for _, tc := range cases {
		got := DefaultBar(p, tc.class, tc.manual, tc.node)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
		lo := build.Loadout{Node: tc.node, Class: tc.class, Manual: tc.manual, SkillBar: got}
		if err := ValidateSlots(p, lo); len(got) > 0 && err != nil {
			t.Errorf("%s: default bar %v refused: %v", tc.name, got, err)
		}
	}
}

// The skills a fitted bar lost, in their original slot order.
func TestRemovedSkills(t *testing.T) {
	cases := []struct {
		name          string
		before, after []build.SkillID
		want          []build.SkillID
	}{
		{"nothing removed", ids("QMJ-A1", "QMJ-A2"), ids("QMJ-A1", "QMJ-A2"), nil},
		{"a slot emptied", ids("QMJ-A1", "QMJ-S2", "QMJ-A3"), ids("QMJ-A1", "", "QMJ-A3"), ids("QMJ-S2")},
		{"trailing slots trimmed", ids("QMJ-S2", "", "QMJ-A3", "QMJ-S1"), ids("", "", "QMJ-A3"), ids("QMJ-S2", "QMJ-S1")},
		{"empty before", nil, nil, nil},
	}
	for _, tc := range cases {
		if got := RemovedSkills(tc.before, tc.after); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
