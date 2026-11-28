package band

import (
	"testing"
)

// testLayout: eight slots, one aptitude level, set 0 on slots 0–5, set 1
// on slots 2–7; transition gear fills empty slots without a floor.
func testLayout() Layout {
	return Layout{Slots: 8, Levels: 1, Filler: true, Sets: []SetShape{{Members: 0b0011_1111}, {Members: 0b1111_1100}}}
}

func newTestStock(t *testing.T, lay Layout) *Stock {
	t.Helper()
	s, err := NewStock(lay)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// setStock puts `real` pieces of set 0 on slots 0.. and `eq` equivalent
// loose pieces on the next slots.
func setStock(t *testing.T, real, eq int) *Stock {
	t.Helper()
	s := newTestStock(t, testLayout())
	for i := range real + eq {
		it := Item{Slot: i, Level: 1, Set: -1, Grade: true, Qualified: 2, Top: 0b11, Ref: int32(i)}
		if i < real {
			it.Set = 0
		} else {
			it.Equiv = 0b01
		}
		s.Add(it)
	}
	return s
}

// DEC-2026-093/095/097: equivalent pieces stand in for set members; the
// counted pieces include at least MinReal real set pieces.
func TestStockRealSetPieces(t *testing.T) {
	cases := []struct {
		combos   []SetCombo
		minReal  int
		real, eq int
		want     bool
	}{
		{[]SetCombo{{4}}, 1, 0, 4, false},
		{[]SetCombo{{4}}, 1, 1, 3, true},
		{[]SetCombo{{6}, {4, 2}}, 4, 3, 3, false},
		{[]SetCombo{{6}, {4, 2}}, 4, 4, 2, true},
		{[]SetCombo{{4}}, 0, 0, 3, false},
	}
	for _, c := range cases {
		req := Requirement{Combos: c.combos, MinReal: c.minReal}
		if got := setStock(t, c.real, c.eq).Feasible(req, ReqSet); got != c.want {
			t.Errorf("%v min %d, %d real + %d equivalent: %v, want %v", c.combos, c.minReal, c.real, c.eq, got, c.want)
		}
	}
}

// Aptitude floors are per slot: a level-0 piece fails a level-1 floor; an
// empty slot without a floor holds transition gear, one with a floor does
// not.
func TestStockAptitudeFloor(t *testing.T) {
	s := newTestStock(t, testLayout())
	s.Add(Item{Slot: 0, Level: 0, Set: -1, Qualified: 1, Ref: 1})
	req := Requirement{}
	if !s.Feasible(req, ReqApt) {
		t.Error("no floor, transition gear elsewhere: infeasible")
	}
	req.Level[0] = 1
	if s.Feasible(req, ReqApt) {
		t.Error("level-0 piece meets a level-1 floor")
	}
	s.Add(Item{Slot: 0, Level: 1, Set: -1, Ref: 2})
	if !s.Feasible(req, ReqApt) {
		t.Error("level-1 piece fails a level-1 floor")
	}
	req.Level[1] = 1
	if s.Feasible(req, ReqApt) {
		t.Error("empty slot with a floor is filled by transition gear")
	}
}

// The conditions are judged jointly: a slot holds one piece. Slot 0 has a
// set piece without qualified affixes and a loose piece with three; the
// set needs slot 0's set piece, so the affix count cannot also use the
// loose one.
func TestStockJoint(t *testing.T) {
	s := newTestStock(t, Layout{Slots: 4, Levels: 0, Filler: true, Sets: []SetShape{{Members: 0b1111}}})
	for i := range 4 {
		s.Add(Item{Slot: i, Set: 0, Grade: true, Ref: int32(i)})
	}
	s.Add(Item{Slot: 0, Set: -1, Grade: true, Qualified: 3, Ref: 10})
	req := Requirement{Combos: []SetCombo{{4}}, MinReal: 4, Qualified: 3}
	if !s.Feasible(req, ReqSet) || !s.Feasible(req, ReqAffix) {
		t.Fatal("each condition alone should hold")
	}
	if s.Feasible(req, ReqSet|ReqAffix) {
		t.Error("set and affixes judged independently")
	}
	refs, ok := s.Assign(req, ReqSet)
	if !ok || len(refs) != 4 || refs[0] != 0 {
		t.Errorf("assignment %v %v, want set piece 0 on slot 0", refs, ok)
	}
}

// Grade slots: the grade flag counts once per slot.
func TestStockGrades(t *testing.T) {
	s := newTestStock(t, testLayout())
	for i := range 4 {
		s.Add(Item{Slot: i, Set: -1, Grade: true, Ref: int32(i)})
	}
	if !s.Feasible(Requirement{Grades: 4}, ReqGrade) || s.Feasible(Requirement{Grades: 5}, ReqGrade) {
		t.Error("grade slot count wrong")
	}
}

// Thresholds: a want of 3 needs the set's next threshold (4 pieces); the
// top threshold counts only top-realm pieces (21 §6).
func TestStockThresholds(t *testing.T) {
	lay := Layout{Slots: 8, Filler: true, Sets: []SetShape{{Members: 0xff, Thresholds: []int{2, 4, 6}, TopLast: true}, {Members: 0xff, Thresholds: []int{2, 4}}}}
	s := newTestStock(t, lay)
	for i := range 6 {
		top := uint16(0b10)
		if i > 0 {
			top |= 0b01
		}
		s.Add(Item{Slot: i, Set: 0, Top: top, Ref: int32(i)})
	}
	if s.Feasible(Requirement{Combos: []SetCombo{{6}}}, ReqSet) {
		t.Error("six pieces with one off the top realm reach the top threshold")
	}
	if !s.Feasible(Requirement{Combos: []SetCombo{{3}}}, ReqSet) {
		t.Error("six pieces do not reach threshold 4 for a want of 3")
	}
	s2 := newTestStock(t, lay)
	for i := range 3 {
		s2.Add(Item{Slot: i, Set: 0, Top: 0b11, Ref: int32(i)})
	}
	if s2.Feasible(Requirement{Combos: []SetCombo{{3}}}, ReqSet) {
		t.Error("three pieces reach a want of 3 without a 3-piece threshold")
	}
}

// Requirements beyond the judgement's state space are refused.
func TestStockRequirementValidate(t *testing.T) {
	lay := testLayout()
	if err := (Requirement{Combos: []SetCombo{{6}, {4, 2}}, MinReal: 4, Grades: 0}).Validate(lay); err != nil {
		t.Errorf("G3 requirement refused: %v", err)
	}
	if err := (Requirement{Combos: []SetCombo{{8, 8}}, MinReal: 8, Grades: 8}).Validate(lay); err == nil {
		t.Error("oversized requirement accepted")
	}
	if _, err := NewStock(Layout{Slots: MaxSlots + 1}); err == nil {
		t.Error("too many slots accepted")
	}
}
