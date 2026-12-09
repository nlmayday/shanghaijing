package econ

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// TeleportFee is the region teleport fee ceil(base × sqrt(r))
// (02_requirements/24 §6.1: 传送费 = ceil(50 × r_destination)). base is the
// route's configured cost; r is the destination region's realm radicand,
// or num.RealmQiRefining (r = 1) for any camp back to 山海城, which is no
// region and takes the lowest multiplier whatever the character's realm.
func TeleportFee(base int64, r num.RealmRadicand) (int64, error) {
	if base < 0 {
		return 0, invalid("teleport base cost %d is negative", base)
	}
	fee, err := r.Scale(base, num.Ceil)
	if err != nil {
		return 0, fmt.Errorf("econ: teleport fee: %w", err)
	}
	return fee, nil
}
