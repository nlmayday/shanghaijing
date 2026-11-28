package item

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func (p Params) effect(id string) (EffectRow, error) {
	for _, e := range p.Effects {
		if e.Effect == id {
			return e, nil
		}
	}
	return EffectRow{}, fmt.Errorf("%w: effect %q", ErrUnknown, id)
}

func (p Params) set(id build.SetID) (SetRow, error) {
	for _, s := range p.Sets {
		if s.Set == id {
			return s, nil
		}
	}
	return SetRow{}, fmt.Errorf("%w: set %q", ErrUnknown, id)
}

// PriceEffect prices an effect by the three rules of 02_requirements/07
// §9.3: permanent stats at the §6/§7 unit prices, conditional values times
// their coverage first, one-off cooldown shields at a share of the shield as
// permanent HP, and a fixed price per functional effect.
func PriceEffect(p Params, effectID string) (EPU, error) {
	e, err := p.effect(effectID)
	if err != nil {
		return EPU{}, err
	}
	total := NewEPU(0, 1)
	for _, c := range e.Components {
		v, err := p.priceComponent(c)
		if err != nil {
			return EPU{}, fmt.Errorf("effect %s: %w", effectID, err)
		}
		total = total.Add(v)
	}
	return total, nil
}

func (p Params) priceComponent(c PriceComponent) (EPU, error) {
	amount := c.Amount
	if c.Coverage.Sign() != 0 {
		amount = amount.Mul(c.Coverage)
	}
	switch c.Kind {
	case CompAxisPercent:
		return p.axisPercentPrice(c.Axis, amount)
	case CompAffixLinear:
		a, err := p.affix(c.Affix)
		if err != nil {
			return EPU{}, err
		}
		top := len(a.Tiers)
		if top == 0 || top > len(p.TierCost) || a.Tiers[top-1] == 0 {
			return EPU{}, fmt.Errorf("%w: affix %s has no T%d to price against", ErrInvalidParams, a.Affix, top)
		}
		perUnit := NewEPU(p.TierCost[top-1]*int64(a.CostCoef), num.RatioScale*a.Tiers[top-1])
		return amount.Mul(perUnit), nil
	case CompLuck:
		return amount.Mul(p.Pricing.LuckEPUPerRating), nil
	case CompCDShield:
		return p.axisPercentPrice(AxisHP, amount.MulFrac(int64(p.Pricing.CDShieldHPRatio), num.BPSScale))
	case CompFunctional:
		return p.Pricing.FunctionalEPU, nil
	}
	return EPU{}, fmt.Errorf("%w: component kind %q", ErrInvalidParams, c.Kind)
}

// axisPercentPrice prices anchor basis points of an axis: axis EPU / share
// per whole anchor (attack 1% = 22, HP 1% = 12.5, defense 1% = 10).
func (p Params) axisPercentPrice(axis AnchorAxis, bps EPU) (EPU, error) {
	t := p.axisTotals()
	var total int64
	var share num.BPS
	switch axis {
	case AxisAttack:
		total, share = t.Attack, p.AxisShare.Attack
	case AxisHP:
		total, share = t.HP, p.AxisShare.HP
	case AxisDefense:
		total, share = t.Defense, p.AxisShare.Defense
	default:
		return EPU{}, fmt.Errorf("%w: axis %q", ErrInvalidParams, axis)
	}
	if share <= 0 {
		return EPU{}, fmt.Errorf("%w: axis share %d", ErrInvalidParams, share)
	}
	return bps.MulFrac(total, int64(share)), nil
}

// PricingViolation is one failed pricing check.
type PricingViolation struct {
	Subject string // "set_id@pieces" or "unique_id"
	Price   EPU
	Limit   EPU
}

// CheckEffectPricing runs the §9.3 checks on the worst instance (pricing
// grade and aptitude): each set threshold's cumulative price against the
// smallest combined reserve of the members that reach it, and each unique's
// price against its cap share of the natural budget. It returns every
// violation; P0-D06 calls it directly.
func CheckEffectPricing(p Params) ([]PricingViolation, error) {
	var out []PricingViolation
	for _, s := range p.Sets {
		v, err := p.checkSetPricing(s)
		if err != nil {
			return nil, err
		}
		out = append(out, v...)
	}
	cap, err := p.share(EquipUnique)
	if err != nil {
		return nil, err
	}
	for _, u := range p.Uniques {
		if u.Effect == "" {
			continue
		}
		price, err := PriceEffect(p, u.Effect)
		if err != nil {
			return nil, err
		}
		natural, err := NaturalBudget(p, u.Slot, p.Pricing.Grade, p.Pricing.Aptitude)
		if err != nil {
			return nil, err
		}
		if limit := natural.MulFrac(int64(cap.ReserveMax), num.BPSScale); price.Cmp(limit) > 0 {
			out = append(out, PricingViolation{Subject: string(u.Unique), Price: price, Limit: limit})
		}
	}
	return out, nil
}

func (p Params) checkSetPricing(s SetRow) ([]PricingViolation, error) {
	reserves := make([]EPU, 0, len(s.Slots))
	for _, slot := range s.Slots {
		n, err := NaturalBudget(p, slot, p.Pricing.Grade, p.Pricing.Aptitude)
		if err != nil {
			return nil, err
		}
		reserves = append(reserves, n.MulFrac(int64(s.Reserve), num.BPSScale))
	}
	slices.SortFunc(reserves, func(a, b EPU) int { return a.Cmp(b) })
	var out []PricingViolation
	cum := NewEPU(0, 1)
	for _, th := range s.Thresholds {
		price, err := PriceEffect(p, th.Effect)
		if err != nil {
			return nil, err
		}
		cum = cum.Add(price)
		if th.Pieces > len(reserves) {
			return nil, fmt.Errorf("%w: set %s threshold %d above %d members", ErrInvalidParams, s.Set, th.Pieces, len(reserves))
		}
		limit := NewEPU(0, 1)
		for _, r := range reserves[:th.Pieces] {
			limit = limit.Add(r)
		}
		if cum.Cmp(limit) > 0 {
			out = append(out, PricingViolation{Subject: fmt.Sprintf("%s@%d", s.Set, th.Pieces), Price: cum, Limit: limit})
		}
	}
	return out, nil
}
