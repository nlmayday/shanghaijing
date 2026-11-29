package band

import (
	"math/bits"
)

// The stock judgement is the one implementation of a band's equipment
// conditions (23 §3; DEC-2026-099): legal set (with equivalent pieces and
// the real set piece floor), grade slots, aptitude floors and qualified
// affixes, judged jointly over one piece per slot. Judge builds a stock of
// a loadout's eight pieces; the graduation simulations (sim, P0-D14) keep
// each character's best pieces in a stock and ask it after every drop.
// Enhancement and souls are not equipment choices and stay outside.

// Conds selects the equipment conditions a stock judgement checks.
type Conds uint8

// Equipment conditions.
const (
	ReqSet Conds = 1 << iota
	ReqGrade
	ReqApt
	ReqAffix
	ReqEquipment = ReqSet | ReqGrade | ReqApt | ReqAffix
)

// Stock limits: slots and sets are bit masks; aptitude levels are "no
// floor" plus at most two floors (other slots, key slots).
const (
	MaxSlots  = 16
	MaxSets   = 16
	MaxLevels = 3
	maxStates = 256
)

// SetShape is one set as the judgement sees it.
type SetShape struct {
	Members    uint16 // member slots
	Thresholds []int  // piece thresholds, ascending; empty: a want of n pieces needs n
	TopLast    bool   // the last threshold counts only top-realm pieces (21 §6)
}

// pieces is the piece count a combination's want needs from the set: the
// smallest threshold at least want, and whether it is the top-realm one.
func (s SetShape) pieces(want int) (int, bool, bool) {
	if len(s.Thresholds) == 0 {
		return want, false, true
	}
	for i, th := range s.Thresholds {
		if th >= want {
			return th, s.TopLast && i == len(s.Thresholds)-1, true
		}
	}
	return 0, false, false
}

// Layout is the shape of a stock.
type Layout struct {
	Slots  int
	Levels int // aptitude floors above "none" (0–2)
	Sets   []SetShape
	Filler bool // an empty slot without a floor holds transition gear (no grade, no qualified affix)
}

// Requirement is a band's equipment conditions in slot index form.
type Requirement struct {
	Combos    []SetCombo // accepted set combinations, highest first; empty: no set condition
	MinReal   int        // real set pieces among the counted ones (DEC-2026-095/097)
	Grades    int        // slots holding a piece of the band's grade or better
	Qualified int        // qualified affixes over the eight pieces
	Level     [MaxSlots]int8
}

// Validate checks that every combination fits the judgement's state space.
func (r Requirement) Validate(lay Layout) error {
	for _, c := range r.Combos {
		if len(c) == 0 || len(c) > 2 {
			return invalid("set combination %v", c)
		}
		nb := 0
		if len(c) == 2 {
			nb = c[1]
		}
		if (c[0]+1)*(nb+1)*(r.Grades+1)*(r.MinReal+1) > maxStates {
			return invalid("set combination %v with %d grade slots and %d real pieces exceeds %d states", c, r.Grades, r.MinReal, maxStates)
		}
	}
	if r.Grades+1 > maxStates {
		return invalid("%d grade slots", r.Grades)
	}
	for i := lay.Slots; i < MaxSlots; i++ {
		if r.Level[i] != 0 {
			return invalid("aptitude floor on slot %d of %d", i, lay.Slots)
		}
	}
	return nil
}

// Item is one candidate piece.
type Item struct {
	Slot      int
	Level     int    // aptitude floors met; a set piece meets every floor (DEC-2026-093), the caller sets it
	Set       int    // set index, −1 for a loose piece or a set the character cannot use
	Grade     bool   // the band's grade or better
	Qualified int    // qualified affixes
	Equiv     uint16 // sets it may stand in for as an equivalent piece (DEC-2026-093)
	Top       uint16 // sets whose top realm it is from
	Ref       int32  // the caller's handle, returned by Assign
}

// entry is the best piece of one table cell: most qualified affixes, the
// earliest on a tie.
type entry struct {
	q   int8
	ref int32
}

var none = entry{q: -1, ref: -1}

// Stock is the best candidate pieces per slot, aptitude level and role.
// It is not safe for concurrent use: Assign keeps its DP trail in it.
type Stock struct {
	lay    Layout
	levels int
	sets   int
	set    []entry // slot, level, set, grade, top
	eq     []entry // slot, level, set, grade, top
	free   []entry // slot, level, grade
	trail  [][maxStates]step
}

// NewStock returns an empty stock.
func NewStock(lay Layout) (*Stock, error) {
	if lay.Slots <= 0 || lay.Slots > MaxSlots || len(lay.Sets) > MaxSets || lay.Levels < 0 || lay.Levels >= MaxLevels {
		return nil, invalid("stock of %d slots, %d sets, %d levels", lay.Slots, len(lay.Sets), lay.Levels)
	}
	s := &Stock{lay: lay, levels: lay.Levels + 1, sets: len(lay.Sets)}
	n := lay.Slots * s.levels * max(s.sets, 1) * 4
	s.set, s.eq, s.free = make([]entry, n), make([]entry, n), make([]entry, lay.Slots*s.levels*2)
	s.Reset()
	return s, nil
}

// Reset empties the stock for reuse (P1-D21: a graduation worker reuses
// one stock for all its characters instead of allocating one each).
func (s *Stock) Reset() {
	for _, t := range [][]entry{s.set, s.eq, s.free} {
		for i := range t {
			t[i] = none
		}
	}
}

func (s *Stock) roleIdx(slot, lv, set, g, top int) int {
	return (((slot*s.levels+lv)*s.sets+set)*2+g)*2 + top
}

func (s *Stock) freeIdx(slot, lv, g int) int { return (slot*s.levels+lv)*2 + g }

func put(t []entry, i int, q int8, ref int32) bool {
	if q > t[i].q {
		t[i] = entry{q: q, ref: ref}
		return true
	}
	return false
}

// Add keeps a piece; it reports whether any table improved.
func (s *Stock) Add(it Item) bool {
	if it.Slot < 0 || it.Slot >= s.lay.Slots {
		return false
	}
	g, q := btoi(it.Grade), int8(min(it.Qualified, 127))
	improved := false
	for l := 0; l <= min(it.Level, s.levels-1); l++ {
		improved = put(s.free, s.freeIdx(it.Slot, l, g), q, it.Ref) || improved
		if it.Set >= 0 && it.Set < s.sets {
			improved = s.putRole(s.set, it, l, it.Set, g, q) || improved
		}
		for m := it.Equiv; m != 0; m &= m - 1 {
			if e := bits.TrailingZeros16(m); e < s.sets && s.lay.Sets[e].Members&(1<<it.Slot) != 0 {
				improved = s.putRole(s.eq, it, l, e, g, q) || improved
			}
		}
	}
	return improved
}

func (s *Stock) putRole(t []entry, it Item, l, set, g int, q int8) bool {
	improved := put(t, s.roleIdx(it.Slot, l, set, g, 0), q, it.Ref)
	if it.Top&(1<<set) != 0 {
		improved = put(t, s.roleIdx(it.Slot, l, set, g, 1), q, it.Ref) || improved
	}
	return improved
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Feasible reports whether one piece per slot meets the selected
// conditions together.
func (s *Stock) Feasible(req Requirement, c Conds) bool {
	_, ok := s.solve(req, c, false)
	return ok
}

// Assign returns, per slot, the Ref of the piece a feasible choice uses
// (−1 for transition gear).
func (s *Stock) Assign(req Requirement, c Conds) ([]int32, bool) {
	return s.solve(req, c, true)
}
