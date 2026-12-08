package item

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func (p Params) affix(id build.AffixID) (AffixRow, error) {
	for _, a := range p.Affixes {
		if a.Affix == id {
			return a, nil
		}
	}
	return AffixRow{}, fmt.Errorf("%w: affix %q", ErrUnknown, id)
}

func (a AffixRow) tierValue(tier int) (int64, error) {
	if tier < 1 || tier > len(a.Tiers) {
		return 0, fmt.Errorf("%w: affix %s tier %d", ErrBadInput, a.Affix, tier)
	}
	return a.Tiers[tier-1], nil
}

// axisUnit returns the per-point unit cost and anchor of an axis.
func (p Params) axisUnit(axis AnchorAxis, node build.Node) (EPU, int64, error) {
	u, err := UnitCost(p, node)
	if err != nil {
		return EPU{}, 0, err
	}
	a, err := p.anchors(node)
	if err != nil {
		return EPU{}, 0, err
	}
	switch axis {
	case AxisAttack:
		return u.Attack, a.Attack, nil
	case AxisHP:
		return u.HP, a.HP, nil
	case AxisDefense:
		return u.Defense, a.Defense, nil
	}
	return EPU{}, 0, fmt.Errorf("%w: axis %q", ErrInvalidParams, axis)
}

// AffixValue returns an affix's stored value at a node: the tier value for
// absolute affixes, round(anchor × tier bps) for anchor-percentage affixes
// (02_requirements/07 §7 "词条数值按装备自身节点锚点计算").
func AffixValue(p Params, id build.AffixID, tier int, node build.Node) (int64, error) {
	a, err := p.affix(id)
	if err != nil {
		return 0, err
	}
	v, err := a.tierValue(tier)
	if err != nil {
		return 0, err
	}
	if a.Axis == AxisNone {
		return v, nil
	}
	_, anchor, err := p.axisUnit(a.Axis, node)
	if err != nil {
		return 0, err
	}
	return num.BPS(v).Apply(anchor, p.AffixRounding)
}

// AffixCost returns an affix's actual EPU at a node: actual value × node
// unit cost × cost coefficient for anchor-percentage affixes, nominal tier
// cost × coefficient for the others (02_requirements/07 §7).
func AffixCost(p Params, af build.Affix, node build.Node) (EPU, error) {
	a, err := p.affix(af.AffixID)
	if err != nil {
		return EPU{}, err
	}
	coef := NewEPU(int64(a.CostCoef), num.RatioScale)
	if a.Axis == AxisNone {
		if af.Tier < 1 || af.Tier > len(p.TierCost) {
			return EPU{}, fmt.Errorf("%w: affix %s tier %d", ErrBadInput, a.Affix, af.Tier)
		}
		return coef.MulInt(p.TierCost[af.Tier-1]), nil
	}
	unit, _, err := p.axisUnit(a.Axis, node)
	if err != nil {
		return EPU{}, err
	}
	return unit.MulInt(af.Value).Mul(coef), nil
}

// AffixNominalCost is the node-independent cost of a tier: anchor bps × axis
// EPU / equipment share × coefficient for anchor-percentage affixes (attack
// T5 = 55), tier cost × coefficient otherwise (lifesteal T5 = 40).
func AffixNominalCost(p Params, id build.AffixID, tier int) (EPU, error) {
	a, err := p.affix(id)
	if err != nil {
		return EPU{}, err
	}
	v, err := a.tierValue(tier)
	if err != nil {
		return EPU{}, err
	}
	coef := NewEPU(int64(a.CostCoef), num.RatioScale)
	if a.Axis == AxisNone {
		if tier > len(p.TierCost) {
			return EPU{}, fmt.Errorf("%w: tier cost T%d", ErrInvalidParams, tier)
		}
		return coef.MulInt(p.TierCost[tier-1]), nil
	}
	t := p.axisTotals()
	axisEPU, share := map[AnchorAxis]int64{AxisAttack: t.Attack, AxisHP: t.HP, AxisDefense: t.Defense}[a.Axis],
		map[AnchorAxis]num.BPS{AxisAttack: p.AxisShare.Attack, AxisHP: p.AxisShare.HP, AxisDefense: p.AxisShare.Defense}[a.Axis]
	if share <= 0 {
		return EPU{}, fmt.Errorf("%w: axis %q", ErrInvalidParams, a.Axis)
	}
	return NewEPU(v*axisEPU, int64(share)).Mul(coef), nil
}

// AffixSources returns the stat sources of a piece's stored affixes alone
// (the affix part of InstanceSources), for callers that supply the base
// stats another way (the 23 §6 ruler bodies of the combat matrix).
func AffixSources(p Params, slot build.SlotID, affixes []build.Affix) ([]attr.Source, error) {
	return p.affixSources(slot, 0, affixes)
}

// affixSources turns stored affixes into stat sources. Attack affixes are
// configured on attr.StatAtkAverage (DEC-2026-056).
func (p Params) affixSources(slot build.SlotID, _ build.Node, affixes []build.Affix) ([]attr.Source, error) {
	var out []attr.Source
	for i, af := range affixes {
		a, err := p.affix(af.AffixID)
		if err != nil {
			return nil, err
		}
		stats := []attr.StatID{a.Stat}
		var conds []attr.ConditionTag
		if a.Condition != "" {
			conds = []attr.ConditionTag{a.Condition}
		}
		for _, st := range stats {
			out = append(out, attr.Source{
				ID:    attr.SourceID(fmt.Sprintf("%s.%s.%d.%s", SourceGroupAffix, slot, i+1, st)),
				Group: SourceGroupAffix, Stat: st, Kind: attr.KindFixed, Layer: attr.LayerPermanent,
				Conditions: conds, Raw: af.Value,
			})
		}
	}
	return out, nil
}

// AptitudeBandOf returns the band of an aptitude: bands are left-closed and
// right-open, the last band's upper bound closed (02_requirements/07 §5).
func AptitudeBandOf(p Params, apt num.BPS) (string, error) {
	for i, b := range p.AptitudeBands {
		last := i == len(p.AptitudeBands)-1
		if apt >= b.Min && (apt < b.Max || (last && apt == b.Max)) {
			return b.Band, nil
		}
	}
	return "", fmt.Errorf("%w: aptitude %d outside every band", ErrBadInput, apt)
}

// ExpectedAffixCount is Σ count × weight / Σ weight for a grade.
func ExpectedAffixCount(p Params, g build.Grade) (float64, error) {
	w, ok := p.Roll.Count[g]
	if !ok {
		return 0, fmt.Errorf("%w: count weights for %q", ErrUnknown, g)
	}
	var sum, weighted uint64
	for k, x := range w {
		sum += x
		weighted += uint64(k) * x
	}
	if sum == 0 {
		return 0, fmt.Errorf("%w: zero count weights for %q", ErrInvalidParams, g)
	}
	return float64(weighted) / float64(sum), nil
}

// legalCandidates returns the slot pool minus chosen families and families
// an exclusion group forbids next to them (02_requirements/07 §7.1).
// blocked lists families a unique's cooldown group forbids (blockedFamilies).
func legalCandidates(p Params, slot build.SlotID, chosen, blocked []build.AffixID) []build.AffixID {
	var out []build.AffixID
	for _, id := range p.Roll.Pools[slot] {
		if slices.Contains(chosen, id) || slices.Contains(blocked, id) || p.excluded(slot, chosen, id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// AffixExcluded reports whether id may not join chosen on a piece of slot
// under the exclusion groups (06_data/04 §6.3), the check generation applies
// to every draw. Constructed instances (GM grants, P2-S06) use it too.
func AffixExcluded(p Params, slot build.SlotID, chosen []build.AffixID, id build.AffixID) bool {
	return p.excluded(slot, chosen, id)
}

func (p Params) excluded(slot build.SlotID, chosen []build.AffixID, id build.AffixID) bool {
	for _, ex := range p.Exclusions {
		if !slices.Contains(ex.Members, id) || slices.Contains(ex.CoexistOnly, slot) {
			continue
		}
		n := 0
		for _, c := range chosen {
			if slices.Contains(ex.Members, c) {
				n++
			}
		}
		if n >= ex.Max {
			return true
		}
	}
	return false
}
