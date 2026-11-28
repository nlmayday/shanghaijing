package item

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// EquipType is budgets.share_by_type.equipment_type (06_data/04 §6.3).
type EquipType string

// Equipment types.
const (
	EquipNormal    EquipType = "NORMAL"
	EquipSetMember EquipType = "SET_MEMBER"
	EquipUnique    EquipType = "UNIQUE"
)

// ShareRange is one share_by_type row (02_requirements/07 §6.1).
type ShareRange struct {
	BaseMin, BaseMax       num.BPS
	ReserveMin, ReserveMax num.BPS
}

// UniqueRow is the budget part of a unique_items row: its slot and the share
// of the natural budget its unique effect reserves.
type UniqueRow struct {
	Unique   build.UniqueID
	Slot     build.SlotID
	Class    build.ClassID // empty = any class
	Reserve  num.BPS       // reserved_budget
	Effect   string        // effect_id; empty for budget-only test rows
	MinGrade build.Grade
}

// Over-budget handling steps (06_data/04 §6.3 overflow_steps), in order.
const (
	ActionLowerBaseShare = "LOWER_BASE_SHARE"
	ActionDowngradeTier  = "DOWNGRADE_TIER_REVERSE"
	ActionRerollCheaper  = "REROLL_CHEAPER_FAMILY"
	ActionDropLast       = "DROP_LAST_AFFIX"
)

// BudgetExact is the exact recheck of 02_requirements/07 §7.2.
type BudgetExact struct {
	Natural  EPU
	Base     EPU // actual base EPU
	Affix    EPU // actual affix EPU
	Reserved EPU // set or unique reservation
}

func equipType(inst build.EquipmentInstance) EquipType {
	switch {
	case inst.UniqueID != "":
		return EquipUnique
	case inst.SetID != "":
		return EquipSetMember
	}
	return EquipNormal
}

func (p Params) share(t EquipType) (ShareRange, error) {
	s, ok := p.Shares[t]
	if !ok {
		return ShareRange{}, fmt.Errorf("%w: share range for %s", ErrUnknown, t)
	}
	return s, nil
}

func (p Params) unique(id build.UniqueID) (UniqueRow, error) {
	for _, u := range p.Uniques {
		if u.Unique == id {
			return u, nil
		}
	}
	return UniqueRow{}, fmt.Errorf("%w: unique %q", ErrUnknown, id)
}

// reserveShare is the reserved share of the natural budget: the unique's own
// reserve, the set member reserve, or the normal piece's (zero) reserve.
func (p Params) reserveShare(inst build.EquipmentInstance) (num.BPS, error) {
	t := equipType(inst)
	if t == EquipUnique {
		u, err := p.unique(inst.UniqueID)
		return u.Reserve, err
	}
	if t == EquipSetMember {
		if set, err := p.set(inst.SetID); err == nil {
			return set.Reserve, nil
		}
	}
	s, err := p.share(t)
	return s.ReserveMin, err
}

func (e EPU) mustMilli() int64 {
	v, _ := e.MulInt(1000).Round(num.HalfUp)
	return v
}

// Recheck computes the actual base EPU, the actual affix EPU and the set or
// unique reservation separately and compares their sum with the natural
// total budget (02_requirements/07 §7, §7.2). The int64 fields of the result
// are thousandths of an EPU, rounded half up, for audit records.
func Recheck(p Params, inst build.EquipmentInstance) (BudgetRecheck, error) {
	t, node, err := p.templateAt(inst.TemplateID, inst.ItemLevel)
	if err != nil {
		return BudgetRecheck{}, err
	}
	natural, err := NaturalBudget(p, t.Slot, inst.Grade, inst.Aptitude)
	if err != nil {
		return BudgetRecheck{}, err
	}
	stats, err := p.scaledBase(t.Slot, node, inst.Grade, inst.Aptitude, inst.BaseShare, 0)
	if err != nil {
		return BudgetRecheck{}, err
	}
	base, err := BaseEPU(p, node, stats)
	if err != nil {
		return BudgetRecheck{}, err
	}
	affix := NewEPU(0, 1)
	for _, a := range inst.Affixes {
		c, err := AffixCost(p, a, node)
		if err != nil {
			return BudgetRecheck{}, err
		}
		affix = affix.Add(c)
	}
	rs, err := p.reserveShare(inst)
	if err != nil {
		return BudgetRecheck{}, err
	}
	ex := BudgetExact{Natural: natural, Base: base, Affix: affix, Reserved: natural.MulFrac(int64(rs), num.BPSScale)}
	return BudgetRecheck{
		Natural: ex.Natural.mustMilli(), Base: ex.Base.mustMilli(), Affix: ex.Affix.mustMilli(), Reserved: ex.Reserved.mustMilli(),
		Exact: ex, Fits: ex.Base.Add(ex.Affix).Add(ex.Reserved).Cmp(ex.Natural) <= 0,
	}, nil
}
