package soul

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RepairCapBasis is what a soul's repair cap is computed from
// (02_requirements/24 §5): a wild soul uses its valuation base and the drop
// chance of the condition it is lost under; a bound soul uses the system
// minimum valuation of a wild soul of its grade and the drop chance of the
// cave tier whose minimum qualifying grade it is. The caller picks the
// basis; the valuation is before × r_soul. FragmentValue is the system
// value of one fragment in spirit stone (02_requirements/11 §7.6).
type RepairCapBasis struct {
	Valuation     int64
	DropRate      num.BPS
	FragmentValue int64
}

// RepairUnitCap is the most one repair unit (PointsPerUnit points) may cost
// in spirit-stone value: cap ratio × drop chance × ceil(valuation × r_soul),
// rounded down (whatever is above the cap is waived, DEC-2026-088).
func RepairUnitCap(p Params, realm build.RealmID, b RepairCapBasis) (int64, error) {
	if b.Valuation <= 0 || b.DropRate < 0 || b.FragmentValue < 0 {
		return 0, fmt.Errorf("%w: repair cap basis %+v", ErrBadInput, b)
	}
	row, err := p.realm(realm)
	if err != nil {
		return 0, err
	}
	val, err := row.Radicand.Scale(b.Valuation, num.Ceil)
	if err != nil {
		return 0, err
	}
	return num.MulDiv(int64(p.Craft.Repair.ExpectedLossCapRatio)*int64(b.DropRate), val, num.BPSScale*num.BPSScale, num.Floor)
}

// CappedRepair is a repair priced with the cap: List is the SOUL-REPAIR-V1
// price, Fragments and SpiritStone what is charged, the waived amounts the
// rest.
type CappedRepair struct {
	List               RepairResult
	Units              int64
	UnitCap            int64
	Fragments          int64
	SpiritStone        int64
	FragmentsWaived    int64
	SpiritStoneWaived  int64
	CompatibilityAfter int
}

// CappedRepairCost prices a repair with the cap of 24 §5 (DEC-2026-088).
// The cap holds for every repair unit, since 24 §5 bounds the cost of
// restoring 10 points: per unit, fragments valued at FragmentValue take the
// cap first (whole fragments only), spirit stone takes what is left, and
// the rest of the list price is waived. An equipped soul is never left
// unrepairable for want of a price.
func CappedRepairCost(p Params, inst build.SoulInstance, cat SourceCategory, points int, b RepairCapBasis) (CappedRepair, error) {
	list, err := RepairCost(p, inst, cat, points)
	if err != nil {
		return CappedRepair{}, err
	}
	unitCap, err := RepairUnitCap(p, inst.SoulRealm, b)
	if err != nil {
		return CappedRepair{}, err
	}
	out := CappedRepair{List: list, Units: list.Units, UnitCap: unitCap, CompatibilityAfter: list.CompatibilityAfter}
	if list.Units == 0 {
		return out, nil
	}
	frag, stone := list.Fragments/list.Units, list.SpiritStone/list.Units
	chargedFrag := frag
	if b.FragmentValue > 0 {
		chargedFrag = min(frag, unitCap/b.FragmentValue)
	}
	chargedStone := min(stone, unitCap-chargedFrag*b.FragmentValue)
	out.Fragments, out.SpiritStone = chargedFrag*list.Units, chargedStone*list.Units
	out.FragmentsWaived, out.SpiritStoneWaived = list.Fragments-out.Fragments, list.SpiritStone-out.SpiritStone
	return out, nil
}

// RepairTierCharge is what one repair unit (tier) is paid with.
type RepairTierCharge struct {
	Fragments   int64 // fragments taken from the player
	SpiritStone int64 // capped spirit stone plus the top-up for missing fragments
}

// RepairPayment is a capped repair paid from the fragments the player
// holds: missing fragments are made up in spirit stone at the fragment
// system value, inside the same tier's cap (DEC-2026-090).
type RepairPayment struct {
	CappedRepair
	FragmentsUsed    int64
	StoneTopUp       int64 // spirit stone paid in place of missing fragments
	SpiritStoneTotal int64 // CappedRepair.SpiritStone + StoneTopUp
	Tiers            []RepairTierCharge
}

// PayRepair prices a capped repair (CappedRepairCost) for a player holding
// held fragments. Fragments are taken first, tier by tier; a tier short of
// fragments pays each missing one at FragmentValue in spirit stone, and the
// top-up counts against that tier's cap.
func PayRepair(p Params, inst build.SoulInstance, cat SourceCategory, points int, b RepairCapBasis, held int64) (RepairPayment, error) {
	if held < 0 {
		return RepairPayment{}, fmt.Errorf("%w: held fragments %d", ErrBadInput, held)
	}
	c, err := CappedRepairCost(p, inst, cat, points, b)
	if err != nil {
		return RepairPayment{}, err
	}
	out := RepairPayment{CappedRepair: c, Tiers: make([]RepairTierCharge, 0, c.Units)}
	if c.Units == 0 {
		return out, nil
	}
	if b.FragmentValue <= 0 && held < c.Fragments {
		return RepairPayment{}, fmt.Errorf("%w: %d fragments short with no fragment value to top up", ErrBadInput, c.Fragments-held)
	}
	frag, stone := c.Fragments/c.Units, c.SpiritStone/c.Units
	left := held
	for range c.Units {
		used := min(frag, left)
		left -= used
		topUp := min((frag-used)*b.FragmentValue, c.UnitCap-used*b.FragmentValue-stone)
		out.Tiers = append(out.Tiers, RepairTierCharge{Fragments: used, SpiritStone: stone + topUp})
		out.FragmentsUsed += used
		out.StoneTopUp += topUp
	}
	out.SpiritStoneTotal = c.SpiritStone + out.StoneTopUp
	return out, nil
}
