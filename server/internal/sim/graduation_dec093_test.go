package sim

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// DEC-2026-093 (23 §3; 07 §9): equivalent loose pieces stand in for set
// members, and set pieces are not held to the aptitude floors. Both the
// condition analysis and the graduation model follow the band judgement.

// classSet returns the class set of class 0 and its slot indices.
func classSet(t *testing.T, p loot.Params) (int8, []int8) {
	t.Helper()
	for i, s := range p.Sets {
		if s.Class == p.Classes[0] {
			var idx []int8
			for _, slot := range s.Slots {
				idx = append(idx, int8(slices.IndexFunc(p.Slots, func(x loot.SlotWeight) bool { return x.Slot == slot })))
			}
			return int8(i), idx
		}
	}
	t.Fatal("class 0 has no class set")
	return -1, nil
}

func baoIndex(t *testing.T, p loot.Params) int8 {
	t.Helper()
	g := int8(slices.Index(p.Grades, p.Replace.MinGrade))
	if g < 0 {
		t.Fatal("no set minimum grade")
	}
	return g
}

func condWorldFor(t *testing.T, b build.Band) *condWorld {
	t.Helper()
	cw, err := newCondWorld(condInput(t, 10), BaseGradScenario(), b)
	if err != nil {
		t.Fatal(err)
	}
	return cw
}

// Eight loose bao pieces at the top aptitude level and many qualified
// affixes meet every condition but the set: DEC-2026-095 needs at least two
// real set pieces beside the equivalent pieces.
func TestCondEquivalentPiecesMeetSet(t *testing.T) {
	cw := condWorldFor(t, build.BandG2)
	ch := cw.newCondChar(0)
	bao, top := baoIndex(t, cw.p), int8(len(cw.aptCum))
	for s := range cw.p.Slots {
		ch.add(gradOutcome{slot: int8(s), class: 0, grade: bao, set: -1, unique: -1}, top, 3, true)
	}
	if ch.feasible(CondSet) {
		t.Error("eight loose bao pieces meet the G2 set condition without real set pieces")
	}
	if !ch.feasible(CondApt | CondGrade | CondAffix) {
		t.Error("eight loose bao pieces at top aptitude do not meet apt+grade+affix")
	}
}

// Class set pieces at the lowest aptitude level fill the G2 set and the
// key slots they sit on; loose pieces elsewhere at the top level.
func TestCondSetPiecesSkipAptitude(t *testing.T) {
	cw := condWorldFor(t, build.BandG2)
	ch := cw.newCondChar(0)
	set, slots := classSet(t, cw.p)
	bao, top := baoIndex(t, cw.p), int8(len(cw.aptCum))
	for s := range cw.p.Slots {
		o := gradOutcome{slot: int8(s), class: 0, grade: bao, set: -1, unique: -1}
		lv := top
		if slices.Contains(slots, int8(s)) {
			o.set, lv = set, 0
		}
		ch.add(o, lv, 3, false)
	}
	if !ch.feasible(CondSet | CondApt) {
		t.Error("low-aptitude set pieces fail the aptitude floor")
	}
}

// The graduation model: loose bao pieces in class-set slots are relevant
// to the G2 set target, but four of them alone do not meet it (DEC-2026-095:
// at least two real set pieces).
func TestGradEquivalentPiecesMeetSet(t *testing.T) {
	in := gradInput(t, 10)
	bd, err := in.band(build.BandG2)
	if err != nil {
		t.Fatal(err)
	}
	w, err := newGradWorld(in, BaseGradScenario(), GradTarget{Band: build.BandG2, Realm: bd.JudgeRealm, Kind: TargetSet})
	if err != nil {
		t.Fatal(err)
	}
	ch := w.newChar(0)
	_, slots := classSet(t, w.p)
	bao := baoIndex(t, w.p)
	for _, s := range slots[:4] {
		o := gradOutcome{slot: s, class: 0, grade: bao, set: -1, unique: -1}
		if !w.keep(o) {
			t.Errorf("loose bao piece in slot %d is not relevant to the set target", s)
		}
		ch.offer(o, 1, srcElite)
	}
	if ok, _ := ch.done(); ok {
		t.Error("four loose bao pieces in class-set slots meet the G2 set target")
	}
	g3 := in
	bd3, _ := g3.band(build.BandG3)
	w3, err := newGradWorld(g3, BaseGradScenario(), GradTarget{Band: build.BandG3, Realm: bd3.JudgeRealm, Kind: TargetFull})
	if err != nil {
		t.Fatal(err)
	}
	if o := (gradOutcome{slot: slots[0], class: 0, grade: bao, set: -1, unique: -1}); !w3.keep(o) {
		t.Error("G3: a loose bao piece in a set slot is not relevant")
	}
}
