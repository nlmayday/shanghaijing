package econ

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RiskInput is one run into a risk area (02_requirements/11 §10).
type RiskInput struct {
	Gross               int64 // acquired asset valuation plus spirit stone
	Supply              int64
	EntryCost           int64
	DeathRate           num.BPS
	SoulDropRate        num.BPS
	QualifyingSoulValue int64 // average losable value of the qualifying soul
	RepairCost          int64 // compatibility repair after a death
	Collateral          bool  // collateral entry without a qualifying wild soul
	CollateralAmount    int64
}

// RiskResult is the exact risk cost and net expectation of one run.
type RiskResult struct {
	FormulaVersion string
	RiskCost       Amount
	Net            Amount
}

// RiskEV returns EV = gross − supply − entry − death rate × (drop rate ×
// losable value + repair); a collateral entry uses the collateral instead
// of the soul value (02_requirements/11 §10; 02_requirements/12 §8).
func RiskEV(p Params, in RiskInput) (RiskResult, error) {
	if !in.DeathRate.IsProbability() || !in.SoulDropRate.IsProbability() || in.QualifyingSoulValue < 0 ||
		in.RepairCost < 0 || in.CollateralAmount < 0 {
		return RiskResult{}, fmt.Errorf("%w: risk input %+v", ErrBadInput, in)
	}
	value := in.QualifyingSoulValue
	if in.Collateral {
		value = in.CollateralAmount
	}
	loss := NewAmount(value, 1).MulFrac(int64(in.SoulDropRate), num.BPSScale).Add(NewAmount(in.RepairCost, 1))
	cost := loss.MulFrac(int64(in.DeathRate), num.BPSScale)
	net := NewAmount(in.Gross-in.Supply-in.EntryCost, 1).Sub(cost)
	return RiskResult{FormulaVersion: p.FormulaVersion, RiskCost: cost, Net: net}, nil
}

// BaselineInput is the hand-calculation scenario of 02_requirements/11 §9.
type BaselineInput struct {
	Players     int64
	HoursPerDay int64
	Realm       build.RealmID
}

// BaselineResult is one day of normal-monster supply for the scenario.
type BaselineResult struct {
	FormulaVersion     string
	Kills              int64
	Equipment          int64
	EquipmentByGrade   []GradeAmount
	Materials          int64
	SoulsMilli         int64 // expected souls ×1000
	StoneDirect        int64 // kills × mean base stone × r, minus one per equipment kill (r = 1 scenario)
	StoneNormalCap     int64 // kills × mean base stone × r
	StoneAllSourcesCap int64 // all-source cap × effective hours
}

// Baseline computes the daily normal-monster supply of the scenario and the
// all-source spirit-stone cap of its effective hours (02_requirements/11 §9).
// Expected counts are rounded down.
func Baseline(p Params, in BaselineInput) (BaselineResult, error) {
	b := p.Trade.Baseline
	if in.Players <= 0 || in.HoursPerDay <= 0 {
		return BaselineResult{}, fmt.Errorf("%w: baseline %+v", ErrBadInput, in)
	}
	l, err := Ledger(p, in.Realm)
	if err != nil {
		return BaselineResult{}, err
	}
	hours := in.Players * in.HoursPerDay
	res := BaselineResult{FormulaVersion: p.FormulaVersion, Kills: hours * b.KillsPerHour}
	f := func(rate num.BPS, scale int64) int64 {
		v, _ := num.MulDiv(res.Kills*scale, int64(rate), num.BPSScale, num.Floor)
		return v
	}
	res.Equipment = f(b.EquipDrop, 1)
	res.Materials = f(b.MaterialDrop, 1)
	res.SoulsMilli = f(b.SoulDrop, milli)
	for _, g := range b.EquipGrades {
		n, _ := g.Share.Apply(res.Equipment, num.Floor)
		res.EquipmentByGrade = append(res.EquipmentByGrade, GradeAmount{Grade: g.Grade, Amount: n})
	}
	mean, err := l.Radicand.Scale((b.StoneMin+b.StoneMax)*res.Kills, num.Floor)
	if err != nil {
		return BaselineResult{}, err
	}
	res.StoneNormalCap = mean / 2
	res.StoneDirect = res.StoneNormalCap - res.Equipment
	res.StoneAllSourcesCap = l.StoneCapAbs * hours
	return res, nil
}
