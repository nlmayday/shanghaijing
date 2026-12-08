package combat

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// PotionTickInput is one tick of a percentage recovery potion
// (02_requirements/24 §3.1: 回灵散 restores 4% of max MP a second for five
// seconds). Ratio is the effects row's share of Max per tick
// (max_mp_ratio_bps); Bonus is the holder's POTION_BONUS, already capped by
// the attribute caps (05 §10.2 药品恢复增幅). The low-tier scaling
// r_item÷r_角色 (24 §3.1) is the item use's to apply to Ratio (P2-A16).
type PotionTickInput struct {
	Max     int64 // holder's max of the restored resource
	Current int64 // holder's current value of it
	Ratio   num.BPS
	Bonus   num.BPS
}

// PotionTick is the amount one tick restores:
// floor(Max × Ratio × (1 + Bonus)), clipped to Max − Current. The design
// gives no rounding for potion recovery; floor is provisional (ISS-263 note).
// A potion tick restoring MP does not spend the five-second recovery budget,
// which covers HP only (05 §6.4).
func PotionTick(in PotionTickInput) (int64, error) {
	switch {
	case in.Max < 0 || in.Current < 0 || in.Current > in.Max:
		return 0, fmt.Errorf("%w: potion current %d of max %d", ErrInvalidInput, in.Current, in.Max)
	case !in.Ratio.IsProbability():
		return 0, fmt.Errorf("%w: potion ratio %d bps", ErrInvalidInput, in.Ratio)
	case in.Bonus < 0 || in.Bonus > num.BPSScale:
		return 0, fmt.Errorf("%w: potion bonus %d bps", ErrInvalidInput, in.Bonus)
	}
	share := int64(in.Ratio) * (num.BPSScale + int64(in.Bonus))
	amt, err := num.MulDiv(in.Max, share, num.BPSScale*num.BPSScale, num.Floor)
	if err != nil {
		return 0, fmt.Errorf("potion tick: %w", err)
	}
	return min(amt, in.Max-in.Current), nil
}
