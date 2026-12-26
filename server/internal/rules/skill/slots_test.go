package skill

import (
	"errors"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// P2-A09: the bar as the client sends it (SkillLoadoutSet: slot order,
// empty slots as ""). A slot past the unlocked ones must be empty; the
// skills on it pass ValidateBar (04 §2.2, §2.4).
func TestValidateSlots(t *testing.T) {
	p := testParams(t)
	ok := map[string]build.Loadout{
		"empty bar":                     loadout(1, "SHA"),
		"all slots empty":               loadout(1, "SHA", "", "", ""),
		"first slot at node 1":          loadout(1, "SHA", "QMJ-A1", "", ""),
		"gap in the middle":             loadout(3, "SHA", "QMJ-A1", "", "QMJ-A3"),
		"one current, other's shallow":  loadout(5, "SHA", "", "QMJ-S2", "QMJ-Q1"),
		"core skill in the second slot": loadout(2, "SHA", "", "QMJ-A2"),
	}
	for name, lo := range ok {
		if err := ValidateSlots(p, lo); err != nil {
			t.Errorf("%s %v: %v", name, lo.SkillBar, err)
		}
	}
	bad := map[string]build.Loadout{
		"skill in a locked slot":  loadout(1, "SHA", "", "QMJ-A1"),
		"four slots":              loadout(5, "SHA", "QMJ-A1", "QMJ-A2", "QMJ-A3", "QMJ-S1"),
		"fourth slot even empty":  loadout(5, "SHA", "QMJ-A1", "QMJ-A2", "QMJ-A3", ""),
		"other manual finisher":   loadout(5, "SHA", "", "QMJ-Q2"),
		"two other-manual skills": loadout(5, "SHA", "QMJ-Q1", "", "QMJ-Q2"),
		"duplicate across a gap":  loadout(3, "SHA", "QMJ-A1", "", "QMJ-A1"),
		"skill not unlocked":      loadout(2, "SHA", "QMJ-A1", "QMJ-A3"),
	}
	for name, lo := range bad {
		if err := ValidateSlots(p, lo); !errors.Is(err, ErrInvalidBar) {
			t.Errorf("%s %v: got %v", name, lo.SkillBar, err)
		}
	}
}

// A manual switch keeps, slot by slot, what the bar rules still accept
// under the new manual and empties the rest; trailing empty slots go.
func TestFitBar(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		name string
		lo   build.Loadout
		want []build.SkillID
	}{
		{"core skills stay", loadout(3, "QING", "QMJ-A1", "QMJ-A2", "QMJ-A3"), ids("QMJ-A1", "QMJ-A2", "QMJ-A3")},
		{"old finisher leaves, old shallow stays", loadout(5, "QING", "QMJ-S1", "QMJ-S2", "QMJ-A1"), ids("QMJ-S1", "", "QMJ-A1")},
		{"trailing finisher trimmed", loadout(5, "QING", "QMJ-A1", "QMJ-S1", "QMJ-S2"), ids("QMJ-A1", "QMJ-S1")},
		{"new manual's skills count as current", loadout(5, "QING", "QMJ-S1", "QMJ-Q1", "QMJ-Q2"), ids("QMJ-S1", "QMJ-Q1", "QMJ-Q2")},
		{"nothing to keep", loadout(5, "QING", "QMJ-S2"), nil},
	}
	for _, tc := range cases {
		got := FitBar(p, tc.lo)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
		if err := ValidateSlots(p, build.Loadout{Node: tc.lo.Node, Class: tc.lo.Class, Manual: tc.lo.Manual, SkillBar: got}); err != nil {
			t.Errorf("%s: fitted bar %v refused: %v", tc.name, got, err)
		}
	}
}

// The manual trial unlocks with the manual's shallow skill (04 §2.2: 节点3
// 功法试修，两条功法的浅层主动): the lowest unlock node of the manual's skills.
func TestManualUnlockNode(t *testing.T) {
	p := testParams(t)
	for _, m := range []build.ManualID{"SHA", "QING"} {
		n, ok := ManualUnlockNode(p, "QMJ", m)
		if !ok || n != 3 {
			t.Errorf("%s: node %d ok %v, want 3", m, n, ok)
		}
	}
	if _, ok := ManualUnlockNode(p, "QMJ", "XUE"); ok {
		t.Error("a manual of another class unlocks for QMJ")
	}
	if got := SlotCount(p, 1); got != 1 {
		t.Errorf("slots at node 1: %d", got)
	}
	if got := SlotCount(p, 5); got != 3 {
		t.Errorf("slots at node 5: %d", got)
	}
}

func TestFind(t *testing.T) {
	p := testParams(t)
	if c, ok := Find(p, "QMJ-S2"); !ok || !c.IsFinisher || c.Route != "SHA" {
		t.Errorf("QMJ-S2: %+v %v", c, ok)
	}
	if _, ok := Find(p, ""); ok {
		t.Error("empty id found")
	}
}

func ids(s ...string) []build.SkillID {
	out := make([]build.SkillID, 0, len(s))
	for _, x := range s {
		out = append(out, build.SkillID(x))
	}
	return out
}
