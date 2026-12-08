package status

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// HIGHEST statuses keep one instance per source (ISS-273②, 总指挥裁决
// 2026-12-08): the strongest instance still running is the effective one,
// in Effects, where everything reads statuses (attribute sources, tags,
// the client); the other sources' instances wait in Held, keep their own
// absolute expiry and take over, strongest first, when the effective one
// ends. Removing one source (leaving a slow zone) leaves the others as
// they are.
//
// The source of an instance is its applying entity, skill and effect
// (Source, Skill, Effect; the rules side's ActiveStatus.Source is "source
// entity and skill or item"): two skills of one caster are two sources, a
// slow zone's slow (the holder itself, no skill, the hazard's effect) is a
// source of its own. Only generic instances go per source; a HIGHEST
// handler or damage-over-time instance stacks as before
// (combat.StackStatus). Held instances never took effect: they end
// without end hooks and are not carried through a map change (no HIGHEST
// status keeps through one today, DEC-2026-072).

// perSource reports whether in stacks per source: a generic instance of a
// HIGHEST status. ok is false for an unregistered status.
func perSource(p combat.Params, in *Instance) (yes, ok bool) {
	d, err := combat.LookupStatus(p, in.Status)
	if err != nil {
		return false, false
	}
	return d.Stack == combat.StackHighest && in.Handler == "" && !in.Periodic, true
}

// sameSource reports whether a and b come from one source.
func sameSource(a, b *Instance) bool {
	return a.Source == b.Source && a.Skill == b.Skill && a.Effect == b.Effect
}

// outranks is the HIGHEST order (combat.StackStatus StackHighest): the
// higher value, then the later expiry.
func outranks(a, b *Instance) bool {
	return a.Value > b.Value || (a.Value == b.Value && a.ExpiresAt > b.ExpiresAt)
}

// addPerSource stacks in onto its source's instance (replaced when in
// outranks it, by the HIGHEST rule) or keeps it as a new source, then makes
// the strongest instance the effective one. It returns that source's layers
// before and after.
func (c *Container) addPerSource(in Instance) (before, after int) {
	before = c.sourceLayers(&in)
	if x := c.findSource(&in); x == nil {
		c.Held = append(c.Held, in)
	} else if outranks(&in, x) {
		*x = refreshed(*x, in)
	}
	c.elect(in.Status)
	return before, c.sourceLayers(&in)
}

// findSource is in's source's instance of its status, effective or held.
func (c *Container) findSource(in *Instance) *Instance {
	for i := range c.Effects {
		if x := &c.Effects[i]; x.Status == in.Status && sameSource(x, in) {
			return x
		}
	}
	for i := range c.Held {
		if x := &c.Held[i]; x.Status == in.Status && sameSource(x, in) {
			return x
		}
	}
	return nil
}

// sourceLayers is the layers of in's status from in's source entity,
// effective and held.
func (c *Container) sourceLayers(in *Instance) int {
	n := c.Stacks(in.Status, in.Source)
	for i := range c.Held {
		if x := &c.Held[i]; x.Status == in.Status && x.Source == in.Source {
			n += max(x.Stacks, 1)
		}
	}
	return n
}

// effectiveOf is the index in Effects of status's effective instance, -1
// without one.
func (c *Container) effectiveOf(status string) int {
	for i := range c.Effects {
		if c.Effects[i].Status == status {
			return i
		}
	}
	return -1
}

// elect makes the strongest of status's effective and held instances the
// effective one and reports whether Effects changed.
func (c *Container) elect(status string) bool {
	b := -1
	for i := range c.Held {
		if h := &c.Held[i]; h.Status == status && (b < 0 || outranks(h, &c.Held[b])) {
			b = i
		}
	}
	if b < 0 {
		return false
	}
	w := c.effectiveOf(status)
	switch {
	case w < 0:
		c.Effects = append(c.Effects, c.Held[b])
		c.Held = slices.Delete(c.Held, b, b+1)
	case outranks(&c.Held[b], &c.Effects[w]):
		c.Effects[w], c.Held[b] = c.Held[b], c.Effects[w]
	default:
		return false
	}
	return true
}

// promote lets the strongest held instance of every status without an
// effective one take over, records it for TakePromoted, and reports
// whether one did.
func (c *Container) promote() bool {
	changed := false
	for i := 0; i < len(c.Held); {
		st := c.Held[i].Status
		if c.effectiveOf(st) < 0 && c.elect(st) {
			c.promoted = append(c.promoted, c.Effects[c.effectiveOf(st)])
			changed = true
			continue // Held shrank: look at index i again
		}
		i++
	}
	return changed
}

// Holds reports whether the instance of creation event created is held:
// stacked but not in effect (no applied event for it yet).
func (c *Container) Holds(created uint64) bool {
	for i := range c.Held {
		if c.Held[i].Created == created {
			return true
		}
	}
	return false
}

// TakePromoted appends to dst the held instances that took over since the
// last call (each once, as it took effect, its own expiry kept) and
// forgets them. An instance taking effect as it is added is not listed:
// the caller applying it reports it.
func (c *Container) TakePromoted(dst []Instance) []Instance {
	if len(c.promoted) == 0 {
		return dst
	}
	dst = append(dst, c.promoted...)
	clear(c.promoted)
	c.promoted = c.promoted[:0]
	return dst
}

// dropHeld removes the held instances matching pred, in place, and
// reports whether one went.
func (c *Container) dropHeld(pred func(*Instance) bool) bool {
	n := len(c.Held)
	kept := c.Held[:0]
	for i := range c.Held {
		if !pred(&c.Held[i]) {
			kept = append(kept, c.Held[i])
		}
	}
	clear(c.Held[len(kept):])
	c.Held = kept
	return len(kept) != n
}

// Unhold finishes a removal from Effects made outside the container
// (leaving a slow zone, a cleanse): the held instances matching the same
// predicate go too, and the strongest remaining source of a status left
// without an effective instance takes over. It reports whether either
// happened.
func (c *Container) Unhold(pred func(*Instance) bool) bool {
	if len(c.Held) == 0 {
		return false
	}
	dropped := c.dropHeld(pred)
	return c.promote() || dropped
}

// updateHeld drops the held instances whose absolute expiry has passed
// and lets the next strongest take over where the effective one ended
// (no allocation: promotion moves into the room expiry left in Effects).
func (c *Container) updateHeld(now num.Millis) bool {
	if len(c.Held) == 0 {
		return false
	}
	c.dropHeld(func(x *Instance) bool { return x.ExpiresAt > 0 && combat.Expired(x.ExpiresAt, now) })
	return c.promote()
}
