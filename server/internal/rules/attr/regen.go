package attr

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// regenScale is the carry unit of RegenMP: one MP is BPSScale × 1000
// (basis points of MP_MAX per second times milliseconds), the same scale
// as the duel timeline's mana.
const regenScale = num.BPSScale * 1000

// RegenMP regenerates mana for elapsed milliseconds at regenBPS of mpMax
// per second (MP_REGEN, 02_requirements/05 §2.1). The fraction below one
// MP is kept in carry (units of 1/regenScale MP) for the next call, so the
// total never depends on how time is sliced. A pool at or above its
// maximum returns the maximum and drops the carry.
func RegenMP(mp, mpMax, regenBPS int64, elapsed num.Millis, carry int64) (int64, int64) {
	if mp >= mpMax {
		return mpMax, 0
	}
	if regenBPS <= 0 || elapsed <= 0 {
		return mp, carry
	}
	acc := carry + mpMax*regenBPS*int64(elapsed)
	mp += acc / regenScale
	if mp >= mpMax {
		return mpMax, 0
	}
	return mp, acc % regenScale
}
