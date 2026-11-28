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
