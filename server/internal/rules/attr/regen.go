package attr

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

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
	return regen(mp, mpMax, regenBPS, elapsed, carry)
}

// RegenHP regenerates HP for elapsed milliseconds at regenBPS of hpMax per
// second: the out-of-combat recovery of DEC-2026-169 (the caller picks the
// field or the camp safe zone rate and decides when it applies). Same
// integer carry as RegenMP: no fraction is lost, none is summed in floats.
func RegenHP(hp, hpMax, regenBPS int64, elapsed num.Millis, carry int64) (int64, int64) {
	return regen(hp, hpMax, regenBPS, elapsed, carry)
}

// HPRegenRates are the out-of-combat HP recovery rates in basis points of
// HP_MAX a second (DEC-2026-169 placeholders, world_runtime.hp_regen_*):
// Field outside a safe zone, SafeZone inside a camp safe zone, and the
// ISS-360 low realm bonus (总指挥 2026-12-27): realm nodes 1 to
// LowRealmMaxNode add LowRealmBonus to Field; later nodes add nothing.
type HPRegenRates struct {
	Field, SafeZone, LowRealmBonus num.BPS
	LowRealmMaxNode                build.Node
}

// PerSecond is the rate a player at node regenerates out of combat. In a
// safe zone it is the larger of SafeZone and the (boosted) field rate:
// ISS-360 gives no rule for the overlap, so a low realm player never
// regenerates slower in camp than in the field.
func (r HPRegenRates) PerSecond(node build.Node, inSafeZone bool) num.BPS {
	rate := r.Field
	if node >= 1 && node <= r.LowRealmMaxNode {
		rate += r.LowRealmBonus
	}
	if inSafeZone {
		rate = max(rate, r.SafeZone)
	}
	return rate
}

// regen adds regenBPS of top per second for elapsed milliseconds to v,
// floor per call with the remainder in carry (1/regenScale units).
func regen(v, top, regenBPS int64, elapsed num.Millis, carry int64) (int64, int64) {
	if v >= top {
		return top, 0
	}
	if regenBPS <= 0 || elapsed <= 0 {
		return v, carry
	}
	acc := carry + top*regenBPS*int64(elapsed)
	v += acc / regenScale
	if v >= top {
		return top, 0
	}
	return v, acc % regenScale
}
