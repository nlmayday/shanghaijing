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
	cw, err := newCondWorldBand(condInput(t, 10), BaseGradScenario(), b)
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

// setTargetWorld is graduation's world of a band's set review target.
func setTargetWorld(t *testing.T, b build.Band) *condWorld {
	t.Helper()
	in := gradInput(t, 10)
	bd, err := in.band(b)
	if err != nil {
		t.Fatal(err)
	}
	cw, err := newCondWorld(CondInput{Grad: in}, BaseGradScenario(), GradTarget{Band: b, Realm: bd.JudgeRealm, Kind: TargetSet})
	if err != nil {
		t.Fatal(err)
	}
	return cw
}

// The graduation model judges with the same stock: four equivalent loose
// bao pieces in class-set slots do not meet the G2 set target
// (DEC-2026-097: at least one real set piece).
func TestGradEquivalentPiecesMeetSet(t *testing.T) {
	cw := setTargetWorld(t, build.BandG2)
	if cw.stop != CondSet {
		t.Fatalf("set target stops at %s", cw.stop)
	}
	ch := cw.newCondChar(0)
	_, slots := classSet(t, cw.p)
	bao := baoIndex(t, cw.p)
	for _, s := range slots[:4] {
		ch.add(gradOutcome{slot: s, class: 0, grade: bao, set: -1, unique: -1}, 0, 0, true)
	}
	if ch.feasible(cw.stop) {
		t.Error("four loose bao pieces in class-set slots meet the G2 set target")
	}
}
