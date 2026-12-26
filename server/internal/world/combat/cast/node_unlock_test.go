package cast_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// P2-A09, 02_requirements/04 §2.2 unlock table: node 1 the basic attack,
// the first core skill and slot; node 2 the second core skill and slot;
// node 3 the third core skill and slot and the shallow skill of both
// manuals (the manual trial); node 5 the finishers of both manuals. The
// lists below are the design table per class (04 §5.2–§8.2 IDs); the
// formal configuration must unlock exactly these, with these slots.
func TestUnlocksByNodeMatchTheDesignTable(t *testing.T) {
	table := map[string]map[build.Node][]build.SkillID{
		"qmj": {1: ids("qmj_a1"), 2: ids("qmj_a2"), 3: ids("qmj_a3", "qmj_s1", "qmj_q1"), 5: ids("qmj_s2", "qmj_q2")},
		"zyw": {1: ids("zyw_a1"), 2: ids("zyw_a2"), 3: ids("zyw_a3", "zyw_j1", "zyw_x1"), 5: ids("zyw_j2", "zyw_x2")},
		"bcd": {1: ids("bcd_a1"), 2: ids("bcd_a2"), 3: ids("bcd_a3", "bcd_d1", "bcd_h1"), 5: ids("bcd_d2", "bcd_h2")},
		"wly": {1: ids("wly_a1"), 2: ids("wly_a2"), 3: ids("wly_a3", "wly_q1", "wly_f1"), 5: ids("wly_q2", "wly_f2")},
	}
	manuals := map[string]build.ManualID{"qmj": "qmj_sha", "zyw": "zyw_jin", "bcd": "bcd_du", "wly": "wly_qi"}
	slots := map[build.Node]int{1: 1, 2: 2, 3: 3, 5: 3}
	m := cast.New(book(t), cast.Config{})
	for class, byNode := range table {
		var want []build.SkillID
		for _, node := range []build.Node{1, 2, 3, 4, 5} {
			want = append(want, byNode[node]...)
			w, c, _ := rig(t, node)
			c.Skills.Class, c.Skills.Manual, c.Skills.Basic = build.ClassID(class), manuals[class], build.SkillID(class+"_a0")
			got := m.UnlockedSkills(w, c)
			if !sameSet(got, want) {
				t.Errorf("%s node %d: unlocked %v, want %v", class, node, got, want)
			}
			n, ok := slots[node]
			if !ok {
				continue
			}
			core := ids(class+"_a1", class+"_a2", class+"_a3")
			if code := m.Equip(w, c, core[:n]); code != 0 {
				t.Errorf("%s node %d: %d core skills refused: %v", class, node, n, code)
			}
			if n < 3 {
				if code := m.Equip(w, c, core[:n+1]); code == 0 {
					t.Errorf("%s node %d: slot %d accepted", class, node, n+1)
				}
			}
		}
	}
}

// A skill above the node can be neither equipped nor cast.
func TestLockedSkillNeitherEquippedNorCast(t *testing.T) {
	m := cast.New(book(t), cast.Config{})
	w, c, _ := rig(t, 3, "qmj_a1")
	if code := m.Equip(w, c, ids("qmj_a1", "qmj_s2")); code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED {
		t.Errorf("equip the finisher at node 3: %v", code)
	}
	c.Skills.Bar = append(c.Skills.Bar, "qmj_s2") // forced onto the bar for the cast check
	if code := m.Submit(w, c, dir(1, "qmj_s2"), t0); code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED {
		t.Errorf("cast the finisher at node 3: %v", code)
	}
}

// A bar by slot keeps its empty slots (SkillLoadoutSet: "" is an empty
// slot), with the same rules.
func TestEquipKeepsEmptySlots(t *testing.T) {
	m := cast.New(book(t), cast.Config{})
	w, c, _ := rig(t, 3)
	if code := m.Equip(w, c, ids("", "qmj_a2", "")); code != 0 {
		t.Fatalf("bar with empty slots: %v", code)
	}
	if !slices.Equal(m.Bar(c), ids("", "qmj_a2", "")) {
		t.Fatalf("bar %v", m.Bar(c))
	}
	if code := m.Equip(w, c, ids("", "", "", "qmj_a1")); code != pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID {
		t.Errorf("fourth slot: %v", code)
	}
}

func ids(s ...string) []build.SkillID {
	out := make([]build.SkillID, 0, len(s))
	for _, x := range s {
		out = append(out, build.SkillID(x))
	}
	return out
}

func sameSet(a, b []build.SkillID) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}
