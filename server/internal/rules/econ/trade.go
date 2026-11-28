package econ

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// TaxParams is tax_rules (06_data/04 §10.1; 02_requirements/11 §7.4, §7.5).
type TaxParams struct {
	TradeRate         num.BPS
	TradeMin          int64
	TransferRate      num.BPS
	TransferMin       int64
	RegionRate        num.BPS
	RegionMin         int64
	RegionRightValid  num.Millis // vein tax right lifetime from production
	GuildShareByCount []num.BPS  // guild share of the base for 1, 2, 3, 4 occupations
}

// GradeAmount is a per-grade base amount.
type GradeAmount struct {
	Grade  build.Grade
	Amount int64
}

// GradeShare is a per-grade probability.
type GradeShare struct {
	Grade build.Grade
	Share num.BPS
}

// ValuationParams is valuation_rules (06_data/04 §10.1; 02_requirements/11 §7.6).
type ValuationParams struct {
	Equipment          []GradeAmount // × r_item, ceil
	Soul               []GradeAmount // × r_soul, ceil
	MaterialBase       int64         // per piece × r_item, ceil
	SoulFragment       int64         // per piece, no multiplier
	SetOrUniqueMult    int64
	TopAptitudeMult    int64
	NaturalLimitMult   int64
	TopAptitudeMin     num.BPS // aptitude from which the top-aptitude multiplier applies
	NaturalLimitMin    num.BPS // aptitude from which the natural-limit multiplier applies instead
	EnhanceInvestShare num.BPS // share of enhancement spirit stone added, ceil
}

// VendorParams is the NPC equipment sale rule (02_requirements/24 §7.1).
type VendorParams struct {
	Base int64 // 2 × weight × Q × r
	Min  int64
	Cap  int64 // outer min (DEC-2026-044)
}

// BaselineParams are the normal-monster inputs of the hand calculation
// (02_requirements/11 §4, §9; the rates are owned by the loot tables).
type BaselineParams struct {
	KillsPerHour int64
	StoneMin     int64 // normal monster base spirit stone, uniform integer range
	StoneMax     int64
	EquipDrop    num.BPS
	EquipGrades  []GradeShare
	MaterialDrop num.BPS
	SoulDrop     num.BPS
}

// TradeParams groups taxes, valuation, vendor and baseline parameters.
type TradeParams struct {
	Tax       TaxParams
	Valuation ValuationParams
	Vendor    VendorParams
	Baseline  BaselineParams
}

func gradeAmount(rows []GradeAmount, g build.Grade) (int64, error) {
	for _, r := range rows {
		if r.Grade == g {
			return r.Amount, nil
		}
	}
	return 0, fmt.Errorf("%w: grade %q", ErrUnknown, g)
}

// validateTrade checks the tax and valuation parameters.
func (p Params) validateTrade() error {
	t := p.Trade
	tx := t.Tax
	for _, r := range []num.BPS{tx.TradeRate, tx.TransferRate, tx.RegionRate} {
		if !r.IsProbability() {
			return invalid("tax rate %d", r)
		}
	}
	if tx.TradeMin < 0 || tx.TransferMin < 0 || tx.RegionMin < 0 || tx.RegionRightValid <= 0 || len(tx.GuildShareByCount) == 0 {
		return invalid("tax minimums, right lifetime or guild shares missing")
	}
	for _, s := range tx.GuildShareByCount {
		if s < 0 || s > tx.RegionRate {
			return invalid("guild share %d above region rate %d", s, tx.RegionRate)
		}
	}
	v := t.Valuation
	if len(v.Equipment) == 0 || len(v.Soul) == 0 || v.SetOrUniqueMult < 1 || v.TopAptitudeMult < 1 || v.NaturalLimitMult < 1 ||
		v.TopAptitudeMin <= 0 || v.NaturalLimitMin < v.TopAptitudeMin || !v.EnhanceInvestShare.IsProbability() {
		return invalid("valuation parameters out of range")
	}
	if t.Vendor.Min < 0 || t.Vendor.Cap < t.Vendor.Min || t.Vendor.Base < 0 {
		return invalid("vendor parameters out of range")
	}
	b := t.Baseline
	var share num.BPS
	for _, g := range b.EquipGrades {
		share += g.Share
	}
	if b.KillsPerHour <= 0 || b.StoneMin > b.StoneMax || b.StoneMin < 1 || share != num.BPSScale {
		return invalid("baseline parameters out of range")
	}
	return nil
}
