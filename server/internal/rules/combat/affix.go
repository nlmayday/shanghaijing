package combat

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Variant affix formulas (02_requirements/10 §6; P2-A10).

// ScaledInterval is a basic attack interval changed by bps (迅捷 −10% =
// −1000): base × (10000 + bps) ÷ 10000, floored (10 §6 gives no rounding;
// the 10 §2 rank intervals scale exactly). The result stays positive.
func ScaledInterval(base num.Millis, bps int64) (num.Millis, error) {
	if base < 0 || bps <= -num.BPSScale {
		return 0, fmt.Errorf("combat: interval %d ms scaled by %d bps", base, bps)
	}
	v, err := num.BPS(num.BPSScale+bps).Apply(int64(base), num.Floor)
	if err != nil {
		return 0, fmt.Errorf("combat: scaled interval: %w", err)
	}
	return num.Millis(v), nil
}

// AuraBonus is a same-affix aura's bonus with n other same-affix units in
// range (共生): n × perUnit, at most cap.
func AuraBonus(n int, perUnit, cap int64) int64 {
	if n <= 0 || perUnit <= 0 {
		return 0
	}
	if int64(n) >= (cap+perUnit-1)/perUnit {
		return cap
	}
	return min(int64(n)*perUnit, cap)
}
