package band

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
)

// P1-D21 基准: the judgement a graduation character asks after every
// improvement, on a G3-like requirement (6 or 4+2 set pieces, four real,
// two grade slots, key-slot floors, sixteen qualified affixes) over a stock
// of random pieces; the reference is the solver before the speed-up.
func benchStock(b *testing.B) (*Stock, Requirement) {
	r := rng.NewGen(21, 2)
	s, err := NewStock(randomLayout(r))
	if err != nil {
		b.Fatal(err)
	}
	for k := range 120 {
		s.Add(randomItem(r, int32(k)))
	}
	req := Requirement{Combos: []SetCombo{{6}, {4, 2}}, MinReal: 4, Grades: 2, Qualified: 16}
	for i := 4; i < 8; i++ {
		req.Level[i] = 2
	}
	if err := req.Validate(s.lay); err != nil {
		b.Fatal(err)
	}
	return s, req
}

func BenchmarkStockFeasible(b *testing.B) {
	s, req := benchStock(b)
	b.ReportAllocs()
	for b.Loop() {
		for c := Conds(1); c <= ReqEquipment; c++ {
			s.Feasible(req, c)
		}
	}
}

func BenchmarkStockFeasibleReference(b *testing.B) {
	s, req := benchStock(b)
	b.ReportAllocs()
	for b.Loop() {
		for c := Conds(1); c <= ReqEquipment; c++ {
			s.refSolve(req, c, false)
		}
	}
}

// assignStock is a G3-like stock where the 4+2 choice holds only on the
// last set pair: sets 0–3 have equivalent pieces on every slot but no real
// piece, set 4 has four real pieces, so every earlier combination's DP
// fails on the real-piece floor first.
func assignStock(b *testing.B) (*Stock, Requirement) {
	lay := Layout{Slots: 8, Levels: 1, Filler: true}
	for range 5 {
		lay.Sets = append(lay.Sets, SetShape{Members: 0xff})
	}
	s, err := NewStock(lay)
	if err != nil {
		b.Fatal(err)
	}
	for k := range 8 {
		s.Add(Item{Slot: k, Level: 1, Set: -1, Grade: true, Qualified: 2, Equiv: 0b0_1111, Ref: int32(k)})
		if k < 4 {
			s.Add(Item{Slot: k, Level: 1, Set: 4, Grade: true, Qualified: 2, Ref: int32(8 + k)})
		}
	}
	req := Requirement{Combos: []SetCombo{{6}, {4, 2}}, MinReal: 4, Grades: 2, Qualified: 9}
	if _, ok := s.Assign(req, ReqEquipment); !ok {
		b.Fatal("the bench stock does not hold")
	}
	return s, req
}

func BenchmarkStockAssign(b *testing.B) {
	s, req := assignStock(b)
	b.ReportAllocs()
	for b.Loop() {
		s.Assign(req, ReqEquipment)
	}
}

func BenchmarkStockAssignReference(b *testing.B) {
	s, req := assignStock(b)
	b.ReportAllocs()
	for b.Loop() {
		s.refSolve(req, ReqEquipment, true)
	}
}
