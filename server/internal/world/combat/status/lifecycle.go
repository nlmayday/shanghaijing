package status

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Saved is one status carried across a map change or saved with the
// character's world state (05_technology/02 §1.1 世界态): its absolute
// expiry, never the remaining time. FromSelf: the holder applied it
// itself (entity IDs are map-local; another source is not kept).
type Saved struct {
	Status, Effect string
	Skill          build.SkillID
	Stacks         int
	Value          int64
	AppliedAt      num.Millis
	ExpiresAt      num.Millis
	FromSelf       bool
	// Dot is a damage-over-time instance's locked part with its own
	// schedule and absolute expiry (nil for others); Ticked the ticks it or
	// a carried handler instance landed; Interval a handler's tick interval
	// (ISS-271①).
	Dot      *combat.DotInstance
	Ticked   int64
	Interval num.Millis
	// Handler is a handler instance's handler_id (the scene exports and
	// imports those through api.Carrier).
	Handler string
}

// KeepsOnMapChange reports whether status's dictionary row keeps it through
// a map change; an empty or unregistered status does not.
func KeepsOnMapChange(p combat.Params, status string) bool { return keeps(p, status, false) }

// keeps reports whether status's dictionary row keeps it through an event
// (on_death or on_map_change KEEP); an empty or unregistered status ends
// (DEC-2026-072 default REMOVE).
func keeps(p combat.Params, status string, onDeath bool) bool {
	if status == "" {
		return false
	}
	d, err := combat.LookupStatus(p, status)
	if err != nil {
		return false
	}
	if onDeath {
		return d.KeepOnDeath
	}
	return d.KeepOnMapChange
}

// ClearOnDeath ends the instances and shields whose status's on_death is
// REMOVE (05 §7.0.1 死亡) and appends the ended instances to ended.
func (c *Container) ClearOnDeath(p combat.Params, ended []Instance) []Instance {
	return c.clearUnless(p, true, ended)
}

// ClearOnMapChange ends the instances and shields whose status's
// on_map_change is REMOVE (换图、离开世界) and appends the ended instances
// to ended.
func (c *Container) ClearOnMapChange(p combat.Params, ended []Instance) []Instance {
	return c.clearUnless(p, false, ended)
}

func (c *Container) clearUnless(p combat.Params, onDeath bool, ended []Instance) []Instance {
	kept := c.Effects[:0]
	for _, x := range c.Effects {
		if keeps(p, x.Status, onDeath) {
			kept = append(kept, x)
			continue
		}
		ended = append(ended, x)
	}
	clear(c.Effects[len(kept):])
	c.Effects = kept
	c.Unhold(func(x *Instance) bool { return !keeps(p, x.Status, onDeath) })
	if !shieldsKept(p, onDeath) {
		clear(c.Shields)
		c.Shields = c.Shields[:0]
	}
	return ended
}

// shieldsKept: shields follow the dictionary's SHIELD rows (§7.0.1 SHIELD;
// rules/combat shields carry no status ID), kept only when there is one
// and every one keeps them.
func shieldsKept(p combat.Params, onDeath bool) bool {
	n := 0
	for _, d := range p.Control.Statuses {
		if d.Category != combat.CategoryShield {
			continue
		}
		if !keeps(p, d.ID, onDeath) {
			return false
		}
		n++
	}
	return n > 0
}

// EndBy ends the instances whose status's end_rules hold rule (for
// example OUT_OF_COMBAT: the school resources when the holder leaves
// combat), only those from source when it is non-zero, and appends them
// to ended.
func (c *Container) EndBy(p combat.Params, rule combat.EndRule, source EntityID, ended []Instance) []Instance {
	kept := c.Effects[:0]
	for _, x := range c.Effects {
		if (source == 0 || x.Source == source) && endsBy(p, x.Status, rule) {
			ended = append(ended, x)
			continue
		}
		kept = append(kept, x)
	}
	clear(c.Effects[len(kept):])
	c.Effects = kept
	c.Unhold(func(x *Instance) bool { return (source == 0 || x.Source == source) && endsBy(p, x.Status, rule) })
	return ended
}

func endsBy(p combat.Params, status string, rule combat.EndRule) bool {
	if status == "" {
		return false
	}
	d, err := combat.LookupStatus(p, status)
	return err == nil && slices.Contains(d.EndRules, rule)
}

// Export appends the statuses a map change keeps (on_map_change KEEP) to
// dst with their absolute expiries, damage over time included with its
// locked snapshot, schedule and ticks landed (ISS-271①). Passives are not
// carried; handler instances are exported by the scene through
// api.Carrier.
func (c *Container) Export(p combat.Params, holder EntityID, dst []Saved) []Saved {
	for i := range c.Effects {
		x := &c.Effects[i]
		if x.Passive || x.Handler != "" || !keeps(p, x.Status, false) {
			continue
		}
		s := Saved{Status: x.Status, Effect: x.Effect, Skill: x.Skill, Stacks: x.Stacks, Value: x.Value,
			AppliedAt: x.AppliedAt, ExpiresAt: x.ExpiresAt, FromSelf: x.Source == holder}
		if x.Periodic {
			d := x.Dot
			s.Dot, s.Ticked, s.Interval = &d, x.Ticked, x.Interval
		}
		dst = append(dst, s)
	}
	return dst
}

// Restore puts saved statuses back on holder entering at now: those whose
// absolute expiry has passed (a damage over time: whose ticks are all
// landed by now) are dropped, the others keep their expiry and schedule
// (the remaining time is what is left of it). created is the last creation
// event used; Restore numbers the restored instances after it and returns
// the last one.
func (c *Container) Restore(saved []Saved, now num.Millis, holder EntityID, created uint64) uint64 {
	for _, s := range saved {
		if gone(s, now) {
			continue
		}
		created++
		x := Instance{Effect: s.Effect, Status: s.Status, Handler: s.Handler, Skill: s.Skill, Stacks: s.Stacks,
			Value: s.Value, AppliedAt: s.AppliedAt, ExpiresAt: s.ExpiresAt, Created: created, Ticked: s.Ticked,
			Interval: s.Interval}
		if s.FromSelf {
			x.Source = holder
		}
		if s.Dot != nil {
			x.Periodic, x.Dot = true, *s.Dot
			x.Dot.Source = sourceKey(x.Source)
		}
		c.Effects = append(c.Effects, x)
	}
	return created
}

// gone reports a saved status with nothing left at now.
func gone(s Saved, now num.Millis) bool {
	if s.Dot != nil {
		return s.Ticked >= s.Dot.TotalTicks()
	}
	return s.ExpiresAt > 0 && combat.Expired(s.ExpiresAt, now)
}

// ExportShields copies the shields a map change keeps (every SHIELD row of
// the dictionary KEEP), with their remaining amounts and absolute expiries
// (ISS-271①); nil otherwise.
func (c *Container) ExportShields(p combat.Params) []combat.Shield {
	if len(c.Shields) == 0 || !shieldsKept(p, false) {
		return nil
	}
	return slices.Clone(c.Shields)
}

// RestoreShields puts carried shields back at now, the expired ones
// dropped.
func (c *Container) RestoreShields(in []combat.Shield, now num.Millis) {
	for _, s := range in {
		if s.ExpiresAt > 0 && combat.Expired(s.ExpiresAt, now) {
			continue
		}
		c.Shields = append(c.Shields, s)
	}
}
