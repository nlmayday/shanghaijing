package combat

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Percentage recovery potions (02_requirements/24 §3.1: 归血散 3% max HP a
// second, 回灵散 4% max MP a second, five seconds), rounded by ISS-266
// (总指挥 2026-12-08):
//
//  1. The whole bottle is computed exactly, without rounding:
//     total = Max × Ratio × Ticks × min(1, r_item ÷ r_holder) × (1 + Bonus).
//  2. Tick k of n = floor(total×k/n) − floor(total×(k−1)/n), so the n ticks
//     sum to exactly floor(total).
//  3. Each tick is clipped to the holder's missing amount at that moment
//     (PotionGrant); the clipped part is not carried to later ticks. After
//     an interruption or death the remaining ticks are void: the caller (the
//     item use of P2-A16) stops ticking, this library keeps no state.
//
// HP ticks then spend the five-second recovery budget (SpendRecovery,
// 05 §6.4); MP ticks do not, the budget covers HP only.

// PotionDose is one bottle. Ratio is the effects row's share of Max per tick
// (max_hp_ratio_bps or max_mp_ratio_bps), Ticks the row's
// floor(duration ÷ interval). The realms are the item's realm_tier and the
// holder's major realm as economy radicands (r = √radicand). Bonus is the
// holder's POTION_BONUS, already capped by the caller to the combat cap
// (05 §10.2, 24 §2).
type PotionDose struct {
	Max                    int64
	Ratio                  num.BPS
	Ticks                  int
	ItemRealm, HolderRealm num.RealmRadicand
	Bonus                  num.BPS
}

// PotionAmount is an exact non-negative amount Num/Den × √(RadNum/RadDen).
type PotionAmount struct {
	Num, Den       int64
	RadNum, RadDen int64
}

// PotionTotal is the exact whole-bottle amount of d.
func PotionTotal(d PotionDose) (PotionAmount, error) {
	switch {
	case d.Max < 0 || d.Ticks < 1:
		return PotionAmount{}, fmt.Errorf("%w: potion max %d, ticks %d", ErrInvalidInput, d.Max, d.Ticks)
	case !d.Ratio.IsProbability() || d.Bonus < 0 || d.Bonus > num.BPSScale:
		return PotionAmount{}, fmt.Errorf("%w: potion ratio %d, bonus %d bps", ErrInvalidInput, d.Ratio, d.Bonus)
	case !d.ItemRealm.Valid() || !d.HolderRealm.Valid():
		return PotionAmount{}, fmt.Errorf("%w: potion realms %d, %d", ErrInvalidInput, d.ItemRealm, d.HolderRealm)
	}
	n, err := num.SafeMul(d.Max, int64(d.Ratio)*int64(d.Ticks))
	if err == nil {
		n, err = num.SafeMul(n, num.BPSScale+int64(d.Bonus))
	}
	if err != nil {
		return PotionAmount{}, fmt.Errorf("potion total: %w", err)
	}
	a := PotionAmount{Num: n, Den: num.BPSScale * num.BPSScale, RadNum: 1, RadDen: 1}
	if d.ItemRealm < d.HolderRealm { // min(1, r_item ÷ r_holder)
		a.RadNum, a.RadDen = int64(d.ItemRealm), int64(d.HolderRealm)
	}
	return a, nil
}

// Floor is floor(a).
func (a PotionAmount) Floor() (int64, error) { return a.floorPart(1, 1) }

// floorPart is floor(a × k ÷ n).
func (a PotionAmount) floorPart(k, n int) (int64, error) {
	top, err := num.SafeMul(a.Num, int64(k))
	if err != nil {
		return 0, fmt.Errorf("potion amount: %w", err)
	}
	bottom, err := num.SafeMul(a.Den, int64(n))
	if err != nil {
		return 0, fmt.Errorf("potion amount: %w", err)
	}
	v, err := num.MulSqrtRatio(top, bottom, a.RadNum, a.RadDen, num.Floor)
	if err != nil {
		return 0, fmt.Errorf("potion amount: %w", err)
	}
	return v, nil
}

// PotionTickAt is tick k (1..n) of a total spread over n ticks:
// floor(total×k/n) − floor(total×(k−1)/n), before clipping.
func PotionTickAt(total PotionAmount, k, n int) (int64, error) {
	if n < 1 || k < 1 || k > n {
		return 0, fmt.Errorf("%w: potion tick %d of %d", ErrInvalidInput, k, n)
	}
	hi, err := total.floorPart(k, n)
	if err != nil {
		return 0, err
	}
	lo, err := total.floorPart(k-1, n)
	if err != nil {
		return 0, err
	}
	return hi - lo, nil
}

// PotionGrant clips a tick to the holder's missing amount max − current; the
// clipped part is lost.
func PotionGrant(tick, current, maxValue int64) (int64, error) {
	if tick < 0 || current < 0 || current > maxValue {
		return 0, fmt.Errorf("%w: potion tick %d at %d of %d", ErrInvalidInput, tick, current, maxValue)
	}
	return min(tick, maxValue-current), nil
}
