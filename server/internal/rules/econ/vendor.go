package econ

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// VendorPrice is the NPC sale price of a legal base piece, accrued as
// equipment_vendor_liability when the piece is generated:
// min(cap, max(min, floor(base × weight × Q × r_item)))
// (02_requirements/24 §7.1; DEC-2026-044).
func VendorPrice(p Params, weight num.BPS, q num.RatioFP, realm build.RealmID) (int64, error) {
	r, err := p.realm(realm)
	if err != nil {
		return 0, err
	}
	if weight < 0 || q < 0 {
		return 0, fmt.Errorf("%w: weight %d Q %d", ErrBadInput, weight, q)
	}
	v := p.Trade.Vendor
	scaled, err := num.SafeMul(v.Base*int64(weight), int64(q))
	if err != nil {
		return 0, err
	}
	raw, err := num.MulSqrtRatio(scaled, num.BPSScale*num.RatioScale, int64(r.Radicand), 1, num.Floor)
	if err != nil {
		return 0, err
	}
	return min(v.Cap, max(v.Min, raw)), nil
}

// KillStoneLoss is the average spirit stone an equipment-producing normal
// kill loses: floor(b × r) − floor((b − 1) × r) averaged over the uniform
// base range (02_requirements/00 §3 note; 02_requirements/11 §4).
func KillStoneLoss(p Params, realm build.RealmID) (Amount, error) {
	r, err := p.realm(realm)
	if err != nil {
		return Amount{}, err
	}
	b := p.Trade.Baseline
	var sum int64
	for base := b.StoneMin; base <= b.StoneMax; base++ {
		hi, err1 := r.Radicand.Scale(base, num.Floor)
		lo, err2 := r.Radicand.Scale(base-1, num.Floor)
		if err1 != nil || err2 != nil {
			return Amount{}, fmt.Errorf("econ: kill stone loss: %v %v", err1, err2)
		}
		sum += hi - lo
	}
	return NewAmount(sum, b.StoneMax-b.StoneMin+1), nil
}

// VendorHourlyResult compares hourly NPC sale proceeds of normal-monster
// equipment with the spirit stone those kills lose (ECO-B07 formula part).
type VendorHourlyResult struct {
	FormulaVersion string
	Sale           Amount // expected proceeds per effective hour
	KillLoss       Amount // spirit stone the equipment kills lose per hour
	WithinLoss     bool
}

// VendorHourly takes the normal-monster equipment flow (kills × drop rate,
// slots equally weighted, grades by the baseline split) and prices every
// piece with VendorPrice.
func VendorHourly(p Params, realm build.RealmID, slotWeights []num.BPS, q map[build.Grade]num.RatioFP) (VendorHourlyResult, error) {
	b := p.Trade.Baseline
	if len(slotWeights) == 0 {
		return VendorHourlyResult{}, fmt.Errorf("%w: no slots", ErrBadInput)
	}
	perPiece := Amount{}
	for _, g := range b.EquipGrades {
		qg, ok := q[g.Grade]
		if !ok {
			return VendorHourlyResult{}, fmt.Errorf("%w: no Q for grade %q", ErrUnknown, g.Grade)
		}
		for _, w := range slotWeights {
			price, err := VendorPrice(p, w, qg, realm)
			if err != nil {
				return VendorHourlyResult{}, err
			}
			perPiece = perPiece.Add(NewAmount(price*int64(g.Share), num.BPSScale*int64(len(slotWeights))))
		}
	}
	loss, err := KillStoneLoss(p, realm)
	if err != nil {
		return VendorHourlyResult{}, err
	}
	pieces := NewAmount(b.KillsPerHour*int64(b.EquipDrop), num.BPSScale)
	res := VendorHourlyResult{FormulaVersion: p.FormulaVersion,
		Sale:     pieces.Mul(perPiece),
		KillLoss: pieces.Mul(loss)}
	res.WithinLoss = res.Sale.Cmp(res.KillLoss) <= 0
	return res, nil
}
