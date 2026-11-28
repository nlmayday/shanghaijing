package econ

import (
	"fmt"
	"math"
	"math/big"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// QuestTotals sums a quest tier.
type QuestTotals struct {
	StoneR        int64
	Cult          num.BPS
	MaterialMilli int64
}

// LedgerReport is the budget picture of one major realm (00 §3–§3.4).
type LedgerReport struct {
	FormulaVersion    string
	Realm             build.RealmID
	Radicand          num.RealmRadicand
	Sources           []StoneSource
	StoneCapR         int64 // sum of source caps, r units
	StoneExpectedR    int64 // sum with every source at its expected value
	StoneCapAbs       int64 // floor(StoneCapR × r)
	CultNormalShare   num.BPS
	CultOtherCap      num.BPS // the non-normal 25%
	CultOtherExpected num.BPS
	Independent       []AccountID // outside the 25%, never borrowed
	QuestSubs         []QuestSub
	QuestTotal        QuestTotals
	QuestCapAbs       RateView // absolute quest caps per effective hour
}

// Ledger returns the budget accounts of a realm with their totals.
func Ledger(p Params, realm build.RealmID) (LedgerReport, error) {
	r, err := p.realm(realm)
	if err != nil {
		return LedgerReport{}, err
	}
	l := LedgerReport{FormulaVersion: p.FormulaVersion, Realm: realm, Radicand: r.Radicand,
		Sources: append([]StoneSource(nil), p.StoneSources...), CultNormalShare: p.NormalCultivationShare}
	for _, s := range p.StoneSources {
		l.StoneCapR += s.CapR
		l.StoneExpectedR += s.ExpectedR
	}
	if l.StoneCapAbs, err = r.Radicand.Scale(l.StoneCapR, num.Floor); err != nil {
		return LedgerReport{}, fmt.Errorf("econ: stone cap: %w", err)
	}
	for _, a := range p.CultAccounts {
		if a.Independent {
			l.Independent = append(l.Independent, a.ID)
			continue
		}
		l.CultOtherCap += a.Cap
		l.CultOtherExpected += a.Expected
	}
	tier, err := p.questTier(r)
	if err != nil {
		return LedgerReport{}, err
	}
	l.QuestSubs = append([]QuestSub(nil), tier.Subs...)
	for _, s := range tier.Subs {
		l.QuestTotal.StoneR += s.StoneR
		l.QuestTotal.Cult += s.Cult
		l.QuestTotal.MaterialMilli += s.MaterialMilli
	}
	l.QuestCapAbs = RateView{
		Stone:       float64(l.QuestTotal.StoneR) * math.Sqrt(float64(r.Radicand)),
		StoneR:      float64(l.QuestTotal.StoneR),
		Cultivation: float64(l.QuestTotal.Cult) * float64(r.StdCultivationPerHour) / num.BPSScale,
		CultS:       float64(l.QuestTotal.Cult) / num.BPSScale,
		Material:    float64(l.QuestTotal.MaterialMilli) / milli,
	}
	return l, nil
}

// StandardR returns R_i of a realm in thousandths: cultivation 0.75S × the
// vector minutes / 60, spirit stone 100r (rounded down at 1/1000), materials
// and expected equipment (00 §3.1).
func StandardR(p Params, realm build.RealmID) (RewardVector, error) {
	r, err := p.realm(realm)
	if err != nil {
		return RewardVector{}, err
	}
	rv := p.RVector
	cult, err := num.MulDiv(r.StdCultivationPerHour*int64(rv.CultivationShare), rv.Minutes*milli, num.BPSScale*minutesPerHour, num.Floor)
	if err != nil {
		return RewardVector{}, err
	}
	stone, err := r.Radicand.Scale(rv.StoneR*milli, num.Floor)
	if err != nil {
		return RewardVector{}, err
	}
	return RewardVector{Cultivation: cult, SpiritStone: stone, Material: rv.MaterialMilli, Equipment: rv.EquipmentMilli}, nil
}

const minutesPerHour = 60

// questCaps returns a quest sub-account's per-hour caps in a realm.
func questCaps(r RealmRow, s QuestSub) caps {
	return caps{
		stoneR:    s.StoneR,
		cult:      new(big.Rat).SetFrac64(r.StdCultivationPerHour*int64(s.Cult), num.BPSScale),
		material:  new(big.Rat).SetFrac64(s.MaterialMilli, milli),
		equipment: new(big.Rat),
	}
}

// budgetCaps returns a non-quest budget account's per-hour caps in a realm.
func (p Params) budgetCaps(r RealmRow, b BudgetAccount) (caps, error) {
	ca, err := p.cultAccount(b.CultAccount)
	if err != nil {
		return caps{}, err
	}
	return caps{
		stoneR:    b.StoneCapR,
		cult:      new(big.Rat).SetFrac64(r.StdCultivationPerHour*int64(ca.Cap), num.BPSScale),
		material:  new(big.Rat).SetFrac64(b.MaterialCapMilli, milli),
		equipment: new(big.Rat).SetFrac64(b.EquipmentCapMilli, milli),
	}, nil
}

// perHour converts one claim of v into a per-effective-hour rate: one-time
// content over the realm's stay, repeat content at its worst frequency
// (00 §3.3, §3.4).
func perHour(r RealmRow, v RewardVector, perHourMilli int64) rates {
	if perHourMilli > 0 {
		return vectorRates(v, perHourMilli, milli)
	}
	return vectorRates(v, milli, r.StayMilliHours)
}
