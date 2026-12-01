package entity

import (
	"slices"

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
	// Counts are the instance's hit counts per target (api.Context
	// HitCount): they end with the instance.
	Counts []HitCount
}

// HitCount is one target's count on an effect instance.
type HitCount struct {
	Target ID
	N      int
}

// countOf is the index of target's count on x, -1 without one.
func (x *Effect) countOf(target ID) int {
	for i := range x.Counts {
		if x.Counts[i].Target == target {
			return i
		}
	}
	return -1
}

// instanceOf is e's first instance of effects row effect, nil without one.
func (e *Entity) instanceOf(effect string) *Effect {
	for i := range e.Combat.Effects {
		if e.Combat.Effects[i].Effect == effect {
			return &e.Combat.Effects[i]
		}
	}
	return nil
}

// HitCount is the count on target of e's first instance of effect (0
// without an instance or a count).
func (e *Entity) HitCount(effect string, target ID) int {
	x := e.instanceOf(effect)
	if x == nil {
		return 0
	}
	if i := x.countOf(target); i >= 0 {
		return x.Counts[i].N
	}
	return 0
}

// IncHitCount adds one to that count and returns it; ok is false when e
// holds no instance of effect.
func (e *Entity) IncHitCount(effect string, target ID) (int, bool) {
	x := e.instanceOf(effect)
	if x == nil {
		return 0, false
	}
	i := x.countOf(target)
	if i < 0 {
		x.Counts = append(slices.Clone(x.Counts), HitCount{Target: target, N: 1})
		return 1, true
	}
	counts := slices.Clone(x.Counts)
	counts[i].N++
	x.Counts = counts
	return counts[i].N, true
}

// ResetHitCount drops target's count from e's first instance of effect.
func (e *Entity) ResetHitCount(effect string, target ID) {
	if x := e.instanceOf(effect); x != nil {
		x.Counts = withoutTarget(x.Counts, target)
	}
}

// ForgetHitCounts drops every count e's instances keep on target (the
// target died or left the map); target 0 drops all of them (e left
// combat).
func (e *Entity) ForgetHitCounts(target ID) {
	for i := range e.Combat.Effects {
		x := &e.Combat.Effects[i]
		if len(x.Counts) == 0 {
			continue
		}
		if target == 0 {
			x.Counts = nil
			continue
		}
		x.Counts = withoutTarget(x.Counts, target)
	}
}

// withoutTarget is counts without target's entry (a new slice when it
// changes: instance copies never share a changed count).
func withoutTarget(counts []HitCount, target ID) []HitCount {
	i := slices.IndexFunc(counts, func(c HitCount) bool { return c.Target == target })
	if i < 0 {
		return counts
	}
	if len(counts) == 1 {
		return nil
	}
	return slices.Delete(slices.Clone(counts), i, i+1)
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
