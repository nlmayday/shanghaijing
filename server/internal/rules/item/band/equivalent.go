package band

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// StandardAptitude is the standard aptitude R = 1.00 of 07 §6 ("标准灵品、
// 标准资质"): the reference set piece an equivalent piece is measured against.
// It is the definition of the coefficient's unit, not a tunable value.
const StandardAptitude = num.BPS(num.BPSScale)

func (p Params) setRow(id build.SetID) (item.SetRow, error) {
	for _, s := range p.Item.Sets {
		if s.Set == id {
			return s, nil
		}
	}
	return item.SetRow{}, fmt.Errorf("%w: set %q", ErrUnknown, id)
}

// Equivalent reports whether a piece is an equivalent loose piece of a set
// (DEC-2026-093; 23 §3; 07 §9): a non-set piece in one of the set's member
// slots whose natural total budget is at least that of a same-grade,
// standard-aptitude set piece of the slot minus the set reserve (07 §6.1).
// A grade below the set's minimum has no same-grade set piece and is never
// equivalent.
func Equivalent(p Params, e build.EquipmentInstance, set build.SetID) (bool, error) {
	s, err := p.setRow(set)
	if err != nil {
		return false, err
	}
	if e.SetID != "" || !slices.Contains(s.Slots, e.Slot) || p.gradeOrder(e.Grade) < p.gradeOrder(s.MinGrade) {
		return false, nil
	}
	own, err := item.NaturalBudget(p.Item, e.Slot, e.Grade, e.Aptitude)
	if err != nil {
		return false, err
	}
	ref, err := item.NaturalBudget(p.Item, e.Slot, e.Grade, StandardAptitude)
	if err != nil {
		return false, err
	}
	need := ref.MulFrac(int64(num.BPSScale-s.Reserve), num.BPSScale)
	return own.Cmp(need) >= 0, nil
}

// setMember is one slot's eligibility for a set: a piece of that set or an
// equivalent piece, whether it is a real piece of the set, and whether it
// is from the set's top realm.
type setMember struct {
	mask, real, top uint16
}

// members finds, per set, the slots that may count toward it.
func (p Params) members(lo build.Loadout, f facts) ([]setMember, error) {
	slotIdx := map[build.SlotID]int{}
	for i, s := range p.Item.Slots {
		slotIdx[s.Slot] = i
	}
	out := make([]setMember, len(p.Item.Sets))
	for si, s := range p.Item.Sets {
		top := p.realmOrder(s.TopRealm)
		for _, e := range lo.Equipment {
			ok := e.SetID == s.Set && slices.Contains(s.Slots, e.Slot)
			if ok {
				out[si].real |= uint16(1) << slotIdx[e.Slot]
			} else {
				var err error
				if ok, err = Equivalent(p, e, s.Set); err != nil {
					return nil, err
				}
			}
			if !ok {
				continue
			}
			bit := uint16(1) << slotIdx[e.Slot]
			out[si].mask |= bit
			if s.TopRealm == "" || f.realms[e.Slot] == top {
				out[si].top |= bit
			}
		}
	}
	return out, nil
}

// reachedWith is the highest threshold a set reaches with the slots in mask
// (0 = none); the top threshold of a set with a top realm needs every
// counted piece from that realm (21 §6).
func reachedWith(s item.SetRow, m setMember, mask uint16) int {
	n, allTop := popcount(mask), mask&m.top == mask
	best := 0
	for i, th := range s.Thresholds {
		if n < th.Pieces {
			continue
		}
		if i == len(s.Thresholds)-1 && s.TopRealm != "" && !allTop {
			continue
		}
		best = th.Pieces
	}
	return best
}

func popcount(m uint16) int {
	n := 0
	for ; m != 0; m &= m - 1 {
		n++
	}
	return n
}

// combosMet reports whether set pieces and equivalent pieces cover one
// accepted combination (23 §3; DEC-2026-093): each slot counts once, toward
// at most one set, and each equivalent piece stands in for one set member.
// At least minReal of the counted pieces must be real set pieces
// (DEC-2026-095: G2 2, G3 4).
func (p Params) combosMet(combos []SetCombo, minReal int, lo build.Loadout, f facts) (bool, error) {
	ms, err := p.members(lo, f)
	if err != nil {
		return false, err
	}
	for _, c := range combos {
		if p.comboMet(c, minReal, ms) {
			return true, nil
		}
	}
	return false, nil
}

func (p Params) comboMet(c SetCombo, minReal int, ms []setMember) bool {
	sets := p.Item.Sets
	for a := range sets {
		full := ms[a].mask
		for sub := full; ; sub = (sub - 1) & full {
			if reachedWith(sets[a], ms[a], sub) >= c[0] && p.restMet(c, minReal-popcount(sub&ms[a].real), ms, a, sub) {
				return true
			}
			if sub == 0 {
				break
			}
		}
	}
	return false
}

// restMet checks the combination's second set on the slots set a left,
// with needReal real set pieces still to find.
func (p Params) restMet(c SetCombo, needReal int, ms []setMember, a int, used uint16) bool {
	if len(c) < 2 {
		return needReal <= 0
	}
	for b, s := range p.Item.Sets {
		left := ms[b].mask &^ used
		if b != a && reachedWith(s, ms[b], left) >= c[1] && popcount(left&ms[b].real) >= needReal {
			return true
		}
	}
	return false
}
