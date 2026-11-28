package timeline

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Statuses, DOTs and shields on the units go through the combat kernel
// (architecture §5 rule D1, §6): the timeline only decides when a rule fires
// and keeps the returned state.

// addStacks applies n stacks of owner's resource i on its holder through
// combat.StackStatus (the dictionary's stack rule and max stacks; the
// duration refreshes on every gain) and, for a DOT status, creates or
// refreshes its DOT instance (combat.NewDot, RefreshDot).
func (r *runState) addStacks(owner *unit, i int, target *unit, skillID build.SkillID, n int, t num.Millis) error {
	d := owner.c.Mechanics.Resources[i]
	h := holderOf(d, owner, target)
	before := r.stacks(owner, i, target)
	expires := never
	if d.Duration > 0 {
		expires = t + d.Duration
	}
	out, err := combat.StackStatus(r.p.Combat, h.statuses, combat.ActiveStatus{
		StatusID: d.Status, Source: owner.c.ID, Stacks: n, ExpiresAt: expires, CreatedEvent: r.hitSeq,
	})
	if err != nil {
		return fmt.Errorf("timeline: status %s on %s: %w", d.Status, h.c.ID, err)
	}
	h.statuses = out
	after := r.stacks(owner, i, target)
	if owner.defs[i].Category == combat.CategoryDOT {
		if err := r.applyDot(owner, d, h, after, t); err != nil {
			return err
		}
	}
	if after > before {
		r.emit(Event{At: t, Kind: EventResource, Source: owner.c.ID, Target: target.c.ID, Skill: skillID, Note: fmt.Sprintf("%s:+%d=%d", d.Status, after-before, after)})
	}
	return nil
}

// applyDot creates the DOT of a new status instance or refreshes the
// existing one (expiry only, no extra tick; 05 §8) and sets its layers. The
// attacker snapshot is locked at the first application.
func (r *runState) applyDot(owner *unit, d ResourceDef, h *unit, layers int, t num.Millis) error {
	fresh := combat.NewDot(owner.c.ID, d.Status, owner.snap, d.TickCoef, d.TickFlat, t, d.Duration, d.TickInterval)
	k := findDot(h.dots, d.Status, owner.c.ID)
	if k < 0 {
		fresh.Stacks = layers
		h.dots = append(h.dots, dotState{d: fresh})
		return nil
	}
	nd, err := combat.RefreshDot(h.dots[k].d, fresh)
	if err != nil {
		return err
	}
	nd.Stacks = layers
	h.dots[k].d = nd
	return nil
}

// consume removes owner's resource i from its holder (combat.ConsumeStatus)
// together with its DOT.
func (r *runState) consume(owner *unit, i int, target *unit, skillID build.SkillID, n int, t num.Millis) error {
	d := owner.c.Mechanics.Resources[i]
	h := holderOf(d, owner, target)
	out, _, ok, err := combat.ConsumeStatus(r.p.Combat, h.statuses, d.Status, owner.c.ID)
	if err != nil {
		return err
	}
	h.statuses = out
	if k := findDot(h.dots, d.Status, owner.c.ID); k >= 0 {
		h.dots = slices.Delete(h.dots, k, k+1)
	}
	if !ok {
		return nil
	}
	r.emit(Event{At: t, Kind: EventResource, Source: owner.c.ID, Target: target.c.ID, Skill: skillID, Note: fmt.Sprintf("%s:-%d=0", d.Status, n)})
	return r.refundMana(owner, d.Status, n, t)
}

// gain applies the hit gains of a skill hit.
func (r *runState) gain(u, target *unit, skillID build.SkillID, t num.Millis) error {
	for i, d := range u.c.Mechanics.Resources {
		if d.OnTarget && r.assumed[d.Status] {
			continue
		}
		for gi, g := range d.Gains {
			if !slices.Contains(g.Skills, skillID) || (g.RequireTarget != "" && !r.has(u, target, g.RequireTarget)) {
				continue
			}
			if g.HitsPerStack > 1 {
				k := counterKey{status: d.Status, holder: holderOf(d, u, target).c.ID, owner: u.c.ID, gain: gi}
				r.counters[k]++
				if r.counters[k] < g.HitsPerStack {
					continue
				}
				r.counters[k] = 0
			}
			if err := r.addStacks(u, i, target, skillID, max(g.Stacks, 1), t); err != nil {
				return err
			}
		}
	}
	return nil
}

// takeHit applies take-hit gains: once per window opened by a commit.
func (r *runState) takeHit(u *unit, t num.Millis) error {
	for i, d := range u.c.Mechanics.Resources {
		for gi, g := range d.Gains {
			for _, s := range g.OnTakeHitAfter {
				at, ok := u.commits[s]
				key := fmt.Sprintf("%s/%d/%s/%d", d.Status, gi, s, at)
				if !ok || !combat.InWindow(at, g.Window, t) || u.windowUsed[key] {
					continue
				}
				u.windowUsed[key] = true
				if err := r.addStacks(u, i, u, s, 1, t); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// periodic resolves the DOT ticks due at t through combat.DotTick (05 §8:
// scheduled from the application, a tick at the expiry counts, locked
// attacker snapshot, no crit, never blocked, no lifesteal or trigger).
func (r *runState) periodic(t num.Millis) error {
	for _, u := range r.units {
		if u.dead {
			continue
		}
		for i, d := range u.c.Mechanics.Resources {
			if u.defs[i].Category != combat.CategoryDOT {
				continue
			}
			for _, tgt := range r.units {
				if tgt.c.Side == u.c.Side {
					continue
				}
				if err := r.tickDot(u, d, tgt, t); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (r *runState) tickDot(u *unit, d ResourceDef, tgt *unit, t num.Millis) error {
	for !tgt.dead {
		k := findDot(tgt.dots, d.Status, u.c.ID)
		if k < 0 || tgt.dots[k].d.TicksUntil(t) <= tgt.dots[k].ticked {
			return nil
		}
		tgt.dots[k].ticked++
		r.hitSeq++
		hit, err := combat.DotTick(r.p.Combat, tgt.dots[k].d, combat.DotTickInput{
			Target: tgt.snap, TargetAnchors: tgt.c.Anchors, Scene: r.sc.Scene, EventID: r.sc.Seed, Seq: r.hitSeq,
		}, r.s)
		if err != nil {
			return fmt.Errorf("timeline: DOT %s %s→%s: %w", d.Status, u.c.ID, tgt.c.ID, err)
		}
		if _, err := r.land(damageInput{from: u, to: tgt, skill: build.SkillID(d.Status)}, hit, t); err != nil {
			return err
		}
	}
	return nil
}

// expire ends the statuses (combat.EndStatuses, rule EXPIRE), DOTs and
// shields (combat.ExpireShields) whose absolute expiry is at or before t.
// It runs after the step's DOT ticks, so a tick at the expiry still lands.
func (r *runState) expire(t num.Millis) error {
	for _, u := range r.units {
		if slices.ContainsFunc(u.statuses, func(s combat.ActiveStatus) bool { return combat.Expired(s.ExpiresAt, t) }) {
			before := u.statuses
			out, err := combat.EndStatuses(r.p.Combat, u.statuses, combat.EndEvent{Rule: combat.EndExpire, At: t})
			if err != nil {
				return err
			}
			u.statuses = out
			if err := r.endBuffs(u, before, t); err != nil {
				return err
			}
		}
		u.dots = slices.DeleteFunc(u.dots, func(d dotState) bool { return combat.Expired(d.d.ExpiresAt, t) })
		u.shields = combat.ExpireShields(combat.TargetState{HP: u.hp, Shields: u.shields}, t).Shields
	}
	return nil
}
