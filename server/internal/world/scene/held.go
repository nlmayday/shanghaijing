package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Held HIGHEST instances (ISS-273②, status/held.go; 总指挥 2026-12-08): an
// instance the container holds behind a stronger source is not in effect,
// so applying it sends no combat.effect.applied; when it takes over it is
// reported as applied then, with what is left of its own time. A
// same-source refresh of the effective instance reports as before.

// justHeld reports whether the instance addInstance just put on holder
// went to Held (addInstance numbers it with s.fight.effectSeq).
func (s *Scene) justHeld(holder *entity.Entity) bool {
	return holder.Combat.Holds(s.fight.effectSeq)
}

// emitPromoted sends combat.effect.applied for the held instances of e
// that took over since the last call: source and effect are the
// instance's, duration_ms what is left of its own expiry (0: none).
func (s *Scene) emitPromoted(t zone.Tick, e *entity.Entity) {
	for _, x := range e.Combat.TakePromoted(nil) {
		var left num.Millis
		if x.ExpiresAt > t.At {
			left = x.ExpiresAt - t.At
		}
		s.emitAppliedFrom(t, x.Source, e, x.Effect, x.Status, left, 0, max(x.Stacks, 1), false)
	}
}
