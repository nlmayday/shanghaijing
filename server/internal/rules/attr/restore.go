package attr

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// RestoreShare is the HP or MP a respawn restores: floor(full × bps /
// 10000), at least 1 while full is positive so a respawned entity is alive
// (02_requirements/12 §10: 复活恢复50%生命和法力; the design names no
// rounding, floor is used).
func RestoreShare(full int64, bps num.BPS) int64 {
	if full <= 0 {
		return 0
	}
	return min(full, max(full*int64(bps)/num.BPSScale, 1))
}
