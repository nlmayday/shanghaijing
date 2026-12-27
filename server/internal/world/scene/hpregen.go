package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// HPRegen is the out-of-combat HP recovery of players (DEC-2026-169, all
// placeholders in world_runtime.hp_regen_*): Delay after the latest combat
// event (05 §2.2, the combat state's events) the player regenerates Field
// of HP_MAX a second, SafeZone inside a safe zone, paid in pulses of
// Interval so a rise is one HP sync per pulse, not one per tick. The first
// pulse lands the tick the delay runs out (ISS-258), then one per Interval.
//
// LowRealmBonus is added to the rate of players at realm nodes 1 to
// LowRealmMaxNode (ISS-360, world_runtime.hp_regen_low_realm_*); the rate
// itself is attr.HPRegenRates.
type HPRegen struct {
	Delay           num.Millis
	Interval        num.Millis
	Field           num.BPS
	SafeZone        num.BPS
	LowRealmBonus   num.BPS
	LowRealmMaxNode build.Node
}

func (r *HPRegen) rates() attr.HPRegenRates {
	return attr.HPRegenRates{Field: r.Field, SafeZone: r.SafeZone, LowRealmBonus: r.LowRealmBonus, LowRealmMaxNode: r.LowRealmMaxNode}
}

// regenHP runs one tick of e's out-of-combat recovery, elapsed since the
// previous tick. In combat, dead, full or not a player: nothing, and the
// partial pulse is dropped. The rise reaches the player and its observers
// through observedHP in the sync phase.
func (s *Scene) regenHP(e *entity.Entity, elapsed num.Millis, hpMax int64) {
	r, c := s.cfg.HPRegen, &e.Combat
	if r == nil || r.Interval <= 0 {
		return
	}
	from := c.LastCombat + r.Delay
	if e.Kind != entity.Player || !e.Alive || c.HP >= hpMax || s.InCombat(e) || s.at < from {
		c.HPRegenAcc, c.HPRegenOn = 0, false
		return
	}
	if c.HPRegenOn {
		c.HPRegenAcc += min(elapsed, s.at-from)
	} else {
		c.HPRegenAcc, c.HPRegenOn = r.Interval, true // the opening pulse
	}
	// ISS-360: low realm bonus by node; in a safe zone the larger of the two rates.
	rate := r.rates().PerSecond(e.Skills.Node, s.InSafeZone(e.Move.Pos()))
	for c.HPRegenAcc >= r.Interval {
		c.HPRegenAcc -= r.Interval
		c.HP, c.HPCarry = attr.RegenHP(c.HP, hpMax, int64(rate), r.Interval, c.HPCarry)
	}
}
