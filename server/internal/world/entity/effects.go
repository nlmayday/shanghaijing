package entity

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Effect is one instance in an entity's effect container (architecture
// §6, P1-A17): which effects row and status it is, where it came from,
// its layers and absolute expiry, and, for damage over time, the formula
// library's instance with the attacker snapshot locked when it was
// applied. Timing, stacking and ticking are the kernel's (world/scene).
type Effect struct {
	Effect  string // skill/effects effect_id
	Status  string // skill/status status_id; empty for handler-only effects
	Handler string // a registered handler_id; empty for the generic handling
	Source  ID
	Skill   build.SkillID
	Stacks  int
	// AppliedAt and ExpiresAt are absolute server times; ExpiresAt 0 never
	// expires (school resources until consumed, death or leaving combat).
	AppliedAt, ExpiresAt num.Millis
	// Created is the creation event (cleanse order, 05 §7.0.1).
	Created uint64
	// Periodic marks damage over time: Dot is the instance, Ticked the
	// ticks landed; Root and Seq are the root event and hit sequence of the
	// application (its ticks' RNG_COMBAT seed: Seq<<16 + tick).
	Periodic  bool
	Dot       combat.DotInstance
	Ticked    int64
	Root, Seq uint64
	// Passive marks a manual node effect the kernel keeps on its holder
	// while the manual and realm grant it (no expiry, no status).
	Passive bool
}

// StacksOf is the layers of status on e from source (0: every source).
func (e *Entity) StacksOf(status string, source ID) int {
	n := 0
	for i := range e.Combat.Effects {
		x := &e.Combat.Effects[i]
		if x.Status == status && (source == 0 || x.Source == source) {
			n += max(x.Stacks, 1)
		}
	}
	return n
}
