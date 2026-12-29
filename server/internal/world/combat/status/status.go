// Package status is an entity's status container (P2-A01; architecture §6;
// 02_requirements/05 §7.0.1): every status, damage over time, school
// resource, handler effect and shield an entity carries, each with its
// source entity, source skill, creation event, layers and absolute expiry.
// Stacking follows the status dictionary through rules/combat
// (StackStatus); expiry, death, leaving combat and map changes end
// instances by each dictionary row's rules. The container holds no clock:
// the map loop passes its tick time. Only the map loop touches a container.
package status

import (
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// EntityID is a map-local entity ID; package entity's ID is this type.
type EntityID uint64

// HitCount is one target's count on an instance (api.Context HitCount).
type HitCount struct {
	Target EntityID
	N      int
}

// Instance is one entry of a container: which effects row and status it
// is, where it came from, its layers and absolute expiry, and, for damage
// over time, the formula library's instance with the attacker snapshot
// locked when it was applied.
type Instance struct {
	Effect  string // skill/effects effect_id
	Status  string // skill/status status_id; empty for handler-only effects
	Handler string // a registered handler_id; empty for the generic handling
	Source  EntityID
	Skill   build.SkillID
	Stacks  int
	// Value is the magnitude HIGHEST stack rules compare (the effects row's
	// flat_value: slow, anti-heal, buff amounts).
	Value int64
	// AppliedAt and ExpiresAt are absolute server times; ExpiresAt 0 never
	// expires (school resources until consumed, death or leaving combat).
	AppliedAt, ExpiresAt num.Millis
	// Created is the creation event (cleanse order, 05 §7.0.1).
	Created uint64
	// ID is the instance ID the client knows the instance by
	// (EffectState.instance_id, P2-S07g): the creation event of the
	// instance as first created, kept through refreshes and stack changes
	// (Created moves to the refreshing application). 0 until a refresh:
	// InstanceID reads Created then.
	ID uint64
	// Interval is a timed handler effect's tick interval (0: no ticks).
	Interval num.Millis
	// Periodic marks damage over time: Dot is the instance, Ticked the
	// ticks landed (handler ticks too); Root and Seq are the root event and
	// hit sequence of the application (its ticks' RNG_COMBAT seed).
	Periodic  bool
	Dot       combat.DotInstance
	Ticked    int64
	Root, Seq uint64
	// Depth is the trigger depth of the event that applied the instance
	// (05 §8.1: 0 from a cast, 1 from a hit hook; P2-A05).
	Depth uint8
	// Passive marks a manual node effect kept on its holder while the
	// manual and realm grant it (no expiry, no status).
	Passive bool
	// Regen is a timed heal by share of a maximum (potions, P2-A03): its
	// ticks come every Interval from AppliedAt.
	Regen Regen
	// Counts are the instance's hit counts per target: they end with the
	// instance.
	Counts []HitCount
	// Area is the ground area holding the instance while its holder stands
	// inside (a slow area, P2-A04): leaving the area ends it (LEAVE_AREA).
	// 0 for every other instance.
	Area uint64
	// SelfScaled marks a stat instance its holder applied in player combat
	// from a row with the PVP self-effect scale: its stat counts scaled
	// (05 §6.5, DEC-2026-073: decided by the caster's state at
	// application; P2-A06).
	SelfScaled bool
}

// Regen is a timed heal by share of HP or MP max (24 §3.1, ISS-266): the
// whole amount is fixed when applied, tick k of Ticks is its exact share
// (combat.PotionTickAt). On is false for every other instance.
type Regen struct {
	On    bool
	MP    bool
	Total combat.PotionAmount
	Ticks int
}

// InstanceID is the instance's stable ID (ID, else its creation event).
func (x *Instance) InstanceID() uint64 {
	if x.ID != 0 {
		return x.ID
	}
	return x.Created
}

// CountOf is the index of target's count on x, -1 without one.
func (x *Instance) CountOf(target EntityID) int {
	for i := range x.Counts {
		if x.Counts[i].Target == target {
			return i
		}
	}
	return -1
}

// Container is one entity's statuses and shields. Effects is in
// application order; Shields are the §6.2 shields the damage pipeline
// absorbs with (rules/combat ApplyDamage, ResolveShield). Held are the
// HIGHEST instances of other sources outranked by the effective one in
// Effects (held.go, ISS-273②).
type Container struct {
	Effects []Instance
	Shields []combat.Shield
	Held    []Instance
	// promoted are the held instances that took over, not yet taken
	// (TakePromoted).
	promoted []Instance
}

// Scratch holds reusable buffers for Add (nil: fresh ones).
type Scratch struct {
	cur []combat.ActiveStatus
	idx []int
}

// Add stacks in onto the container by its status's dictionary rule
// (combat.StackStatus, 05 §7.0.1) and returns the layers of that status
// from that source before and after. An instance without a status is
// added as it is. A refreshed instance keeps its hit counts; a refreshed
// damage over time keeps its schedule and the ticks landed (05 §8: no
// extra tick). A generic HIGHEST instance keeps one instance per source
// (addPerSource, ISS-273②). The caller sets in.Created.
func (c *Container) Add(p combat.Params, in Instance, buf *Scratch) (before, after int, err error) {
	if in.Status == "" {
		c.Effects = append(c.Effects, in)
		return 0, 1, nil
	}
	if yes, _ := perSource(p, &in); yes {
		before, after = c.addPerSource(in)
		return before, after, nil
	}
	if buf == nil {
		buf = &Scratch{}
	}
	before = c.Stacks(in.Status, in.Source)
	cur, idx := buf.cur[:0], buf.idx[:0]
	for i := range c.Effects {
		if x := &c.Effects[i]; x.Status != "" {
			cur, idx = append(cur, activeOf(x)), append(idx, i)
		}
	}
	buf.cur, buf.idx = cur, idx
	out, err := combat.StackStatus(p, cur, activeOf(&in))
	if err != nil {
		return 0, 0, fmt.Errorf("status: effect %s: %w", in.Effect, err)
	}
	if len(out) > len(cur) {
		in.Stacks = out[len(out)-1].Stacks
		in.Dot.Stacks = in.Stacks
		c.Effects = append(c.Effects, in)
	}
	for k := range cur {
		if out[k] != cur[k] {
			in.Stacks = out[k].Stacks
			c.Effects[idx[k]] = refreshed(c.Effects[idx[k]], in)
		}
	}
	return before, c.Stacks(in.Status, in.Source), nil
}

// refreshed is old replaced by in: hit counts stay, and a same-source
// damage over time moves its expiry only.
func refreshed(old, in Instance) Instance {
	x := in
	x.Counts = old.Counts
	x.ID = old.InstanceID()
	if old.Periodic && in.Periodic {
		if d, err := combat.RefreshDot(old.Dot, in.Dot); err == nil {
			x.Dot, x.Ticked, x.Root, x.Seq, x.AppliedAt = d, old.Ticked, old.Root, old.Seq, old.AppliedAt
		}
	}
	if x.Periodic {
		x.Dot.Stacks = x.Stacks // a layered damage over time ticks at its layers (04 §7.3)
	}
	return x
}

func activeOf(x *Instance) combat.ActiveStatus {
	return combat.ActiveStatus{StatusID: x.Status, Effect: x.Effect, Source: sourceKey(x.Source), Value: x.Value,
		Stacks: max(x.Stacks, 1), ExpiresAt: x.ExpiresAt, CreatedEvent: x.Created}
}

// sourceKey is the rules-side source of an entity: its decimal ID.
func sourceKey(id EntityID) string { return strconv.FormatUint(uint64(id), 10) }

// Stacks is the layers of status from source (0: every source).
func (c *Container) Stacks(status string, source EntityID) int {
	n := 0
	for i := range c.Effects {
		x := &c.Effects[i]
		if x.Status == status && (source == 0 || x.Source == source) {
			n += max(x.Stacks, 1)
		}
	}
	return n
}

// Reset empties the container (a monster walking home, 10 §4).
func (c *Container) Reset() {
	clear(c.Effects)
	clear(c.Held)
	clear(c.promoted)
	c.Effects, c.Shields, c.Held, c.promoted = c.Effects[:0], c.Shields[:0], c.Held[:0], c.promoted[:0]
}
