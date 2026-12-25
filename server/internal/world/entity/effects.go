package entity

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/status"
)

// Effect is one instance in an entity's status container (P2-A01,
// world/combat/status; architecture §6): which effects row and status it
// is, where it came from, its layers and absolute expiry. Timing,
// stacking and ticking are the container's and the kernel's.
type Effect = status.Instance

// EffectMark is what the scene compares to tell an effect's change
// (P2-S07g): the instance ID, the shield kind for a shield (empty for a
// container instance), layers, absolute expiry, a shield's remaining
// amount, and whether it is damage over time (it ends after its last tick,
// which may come before its expiry).
type EffectMark struct {
	ID        uint64
	Shield    string
	Stacks    int
	ExpiresAt num.Millis
	Remaining int64
	Periodic  bool
}

// HitCount is one target's count on an effect instance.
type HitCount = status.HitCount

// Regen is a timed heal instance's dose (potions, P2-A03).
type Regen = status.Regen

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
	if i := x.CountOf(target); i >= 0 {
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
	i := x.CountOf(target)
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
func (e *Entity) StacksOf(st string, source ID) int { return e.Combat.Stacks(st, source) }
