package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// HPRegen is the out-of-combat HP recovery of players (DEC-2026-169, all
// placeholders in world_runtime.hp_regen_*): Delay after the latest combat
// event (05 §2.2, the combat state's events) the player regenerates Field
// of HP_MAX a second, SafeZone inside a safe zone, paid in pulses of
// Interval so a rise is one HP sync per pulse, not one per tick. The first
// pulse lands the tick the delay runs out (ISS-258), then one per Interval.
type HPRegen struct {
	Delay    num.Millis
	Interval num.Millis
	Field    num.BPS
	SafeZone num.BPS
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
	rate := r.Field
	if s.InSafeZone(e.Move.Pos()) {
		rate = r.SafeZone
	}
	for c.HPRegenAcc >= r.Interval {
		c.HPRegenAcc -= r.Interval
		c.HP, c.HPCarry = attr.RegenHP(c.HP, hpMax, int64(rate), r.Interval, c.HPCarry)
	}
}
