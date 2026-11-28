package econ

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// ContentItem is one piece of quest content booked to a sub-account: the
// total reward of the content (e.g. a main-quest chapter) for one-time items,
// or one completion for repeat items.
type ContentItem struct {
	Sub          SubBudgetID
	Vector       RewardVector
	PerHourMilli int64 // worst-case completions per hour ×1000; 0 = one-time, amortized over the stay
}

// Occupancy is the per-hour use of the quest sub-accounts of a realm.
type Occupancy struct {
	FormulaVersion string
	Subs           map[SubBudgetID]RateView
	Total          RateView
	WithinCaps     bool
	Violations     []string
}

// QuestOccupancy amortizes quest content of a realm onto its sub-accounts
// and checks each against its cap (00 §3.4).
func QuestOccupancy(p Params, realm build.RealmID, items []ContentItem) (Occupancy, error) {
	r, err := p.realm(realm)
	if err != nil {
		return Occupancy{}, err
	}
	tier, err := p.questTier(r)
	if err != nil {
		return Occupancy{}, err
	}
	sums := map[SubBudgetID]rates{}
	total := zeroRates()
	for _, it := range items {
		if it.Vector.negative() || it.PerHourMilli < 0 {
			return Occupancy{}, fmt.Errorf("%w: content item %+v", ErrBadInput, it)
		}
		if _, err := tier.sub(it.Sub); err != nil {
			return Occupancy{}, err
		}
		rt := perHour(r, it.Vector, it.PerHourMilli)
		sums[it.Sub] = sums[it.Sub].add(rt)
		total = total.add(rt)
	}
	o := Occupancy{FormulaVersion: p.FormulaVersion, Subs: map[SubBudgetID]RateView{}, Total: total.view(r), WithinCaps: true}
	for id, rt := range sums {
		s, _ := tier.sub(id)
		o.Subs[id] = rt.view(r)
		over := rt.over(questCaps(r, s), r.Radicand)
		if s.Reserve && !isZeroRates(rt) {
			over = append(over, ComponentSpiritStone)
		}
		for _, c := range over {
			o.WithinCaps = false
			o.Violations = append(o.Violations, fmt.Sprintf("%s %s", id, c))
		}
	}
	return o, nil
}

func isZeroRates(a rates) bool {
	return a.cult.Sign() == 0 && a.stone.Sign() == 0 && a.material.Sign() == 0 && a.equipment.Sign() == 0
}
