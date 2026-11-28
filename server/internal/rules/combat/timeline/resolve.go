package timeline

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// damageInput is one hit through the single damage pipeline.
type damageInput struct {
	from, to *unit
	skill    build.SkillID
	coef     num.RatioFP
	flat     int64
	group    int64 // extra output group, bps
	canCrit  bool
	block    bool
	depth    int  // 0 = root event, 1 = derived (05 §8.1)
	basic    bool // a basic attack (basic lifesteal); ticks and derived hits never lifesteal
	steal    bool // eligible for lifesteal
}

// deal resolves one hit, applies it and records it; it returns the HP lost.
func (r *runState) deal(in damageInput, t num.Millis) (combat.HitResult, int64, error) {
	r.hitSeq++
	atk := in.from.snap
	if in.group != 0 {
		i, _ := attr.StatDamageBonus.Index()
		atk.Values[i] += in.group
	}
	hit, err := combat.ResolveHit(r.p.Combat, combat.HitInput{
		EventID: r.sc.Seed, HitSeq: r.hitSeq, Attacker: atk, Target: in.to.snap, TargetAnchors: in.to.c.Anchors,
		Skill: in.skill, Coefficient: in.coef, FlatDamage: in.flat, Scene: r.sc.Scene, Blockable: in.block, CanCrit: in.canCrit,
	}, r.s)
	if err != nil {
		return combat.HitResult{}, 0, fmt.Errorf("timeline: hit %s→%s: %w", in.from.c.ID, in.to.c.ID, err)
	}
	dmg, err := combat.ApplyDamage(r.p.Combat, hit, combat.TargetState{HP: in.to.hp, Shields: in.to.shields})
	if err != nil {
		return combat.HitResult{}, 0, err
	}
	in.to.hp, in.to.shields = dmg.Target.HP, dmg.Target.Shields
	in.from.bd.TotalDamage += dmg.HPDamage
	in.from.bd.DamageBySource[string(in.skill)] += dmg.HPDamage
	r.emit(Event{At: t, Kind: EventHit, Source: in.from.c.ID, Target: in.to.c.ID, Skill: in.skill, Hit: hit, Damage: dmg})
	if dmg.HPDamage > 0 {
		r.takeHit(in.to, t)
		if in.steal {
			if err := r.lifesteal(in, dmg.HPDamage, t); err != nil {
				return combat.HitResult{}, 0, err
			}
		}
	}
	return hit, dmg.HPDamage, nil
}

// lifesteal heals the attacker from actual HP loss (05 §6.3).
func (r *runState) lifesteal(in damageInput, loss int64, t num.Millis) error {
	rate := attr.StatSkillLifesteal
	if in.basic {
		rate = attr.StatBasicLifesteal
	}
	if stat(&in.from.snap, rate) <= 0 {
		return nil
	}
	u := in.from
	res, w, err := combat.ResolveLifesteal(r.p.Combat, combat.LifestealInput{
		Attacker: u.snap, Scene: r.sc.Scene, HPLoss: loss, Basic: in.basic, Authorised: !in.basic,
		Missing: stat(&u.snap, attr.StatHPMax) - u.hp, AttackerInPVP: r.pvp(), At: t,
	}, u.recovery)
	if err != nil {
		return err
	}
	u.recovery = w
	u.hp += res.Effective
	u.bd.TotalHealing += res.Effective
	r.emit(Event{At: t, Kind: EventHeal, Source: u.c.ID, Target: u.c.ID, Skill: in.skill, Heal: res, Note: "lifesteal"})
	return nil
}

// resolve runs one committed hit: mechanic modifiers and consumption, the
// damage pipeline, resource gains, cooldown rules, triggers and controls.
func (r *runState) resolve(h pendingHit, t num.Millis) error {
	if h.to.dead {
		return nil
	}
	if h.c.Coefficient != 0 || h.c.FlatValue != 0 {
		mods := r.mods(h, t)
		coef := h.c.Coefficient
		if mods.coef != 0 {
			coef = mods.coef
		}
		coef, _ = coef.Mul(mods.factor, num.Floor)
		hit, _, err := r.deal(damageInput{from: h.from, to: h.to, skill: h.c.SkillID, coef: coef, flat: h.c.FlatValue,
			group: mods.group, canCrit: true, block: h.c.Blockable, basic: h.c.Route == skill.RouteBasic, steal: true}, t)
		if err != nil {
			return err
		}
		r.gain(h.from, h.to, h.c.SkillID, t)
		r.cooldownRules(h.from, h.to, h.c.SkillID, t)
		if err := r.trigger(h.from, h.to, hit, t); err != nil {
			return err
		}
	}
	for _, id := range h.c.ApplyEffectIDs {
		if err := r.control(h, id, t); err != nil {
			return err
		}
	}
	return nil
}

// mods applies the consume rules, skill modifiers and distance bands of a
// hit (consuming stacks as it goes).
func (r *runState) mods(h pendingHit, t num.Millis) hitMods {
	m := hitMods{factor: num.RatioOne}
	mech := h.from.c.Mechanics
	for _, d := range mech.Resources {
		for _, cr := range d.Consumes {
			if cr.Skill != h.c.SkillID {
				continue
			}
			n := r.res.stacks(d, h.from, h.to, t)
			if n < max(cr.MinStacks, 1) {
				m.scale(cr.Without)
				continue
			}
			m.group += int64(cr.Group) + int64(cr.GroupPerStack)*int64(n)
			switch {
			case cr.CoefPerStack != 0:
				m.coef = cr.CoefPerStack * num.RatioFP(n)
			case cr.CoefOverride != 0:
				m.coef = cr.CoefOverride
			}
			if cr.Mode == ConsumeAll && !(d.OnTarget && r.res.assumed[d.ID]) {
				s := r.res.get(keyFor(d, h.from, h.to), t)
				s.stacks, s.expires = 0, 0
				r.emit(Event{At: t, Kind: EventResource, Source: h.from.c.ID, Target: h.to.c.ID, Skill: h.c.SkillID, Note: fmt.Sprintf("%s:-%d=0", d.ID, n)})
			}
		}
	}
	sm := mech.skillMod(h.c.SkillID)
	m.group += int64(sm.Group)
	if r.sc.TargetCount <= 1 {
		m.scale(sm.SingleTarget)
	}
	for _, b := range mech.Distance {
		if r.sc.Distance >= b.Min && r.sc.Distance <= b.Max {
			m.scale(b.Factor)
		}
	}
	return m
}

// addStacks adds n stacks (capped) and refreshes the duration.
func (r *runState) addStacks(d ResourceDef, owner, target *unit, skillID build.SkillID, n int, t num.Millis) {
	s := r.res.get(keyFor(d, owner, target), t)
	before := s.stacks
	s.stacks = min(s.stacks+n, d.MaxStacks)
	if d.Duration > 0 {
		s.expires = t + d.Duration
	}
	if s.stacks > before {
		r.emit(Event{At: t, Kind: EventResource, Source: owner.c.ID, Target: target.c.ID, Skill: skillID, Note: fmt.Sprintf("%s:+%d=%d", d.ID, s.stacks-before, s.stacks)})
	}
}

// gain applies the hit gains of a skill hit.
func (r *runState) gain(u, target *unit, skillID build.SkillID, t num.Millis) {
	for _, d := range u.c.Mechanics.Resources {
		if d.OnTarget && r.res.assumed[d.ID] {
			continue
		}
		for gi, g := range d.Gains {
			if !slices.Contains(g.Skills, skillID) || (g.RequireTarget != "" && !r.res.has(u, target, g.RequireTarget, t)) {
				continue
			}
			if g.HitsPerStack > 1 {
				s := r.res.get(keyFor(d, u, target), t)
				s.hits[gi]++
				if s.hits[gi] < g.HitsPerStack {
					continue
				}
				s.hits[gi] = 0
			}
			r.addStacks(d, u, target, skillID, max(g.Stacks, 1), t)
		}
	}
}

// takeHit applies take-hit gains: once per window opened by a commit.
func (r *runState) takeHit(u *unit, t num.Millis) {
	for _, d := range u.c.Mechanics.Resources {
		for gi, g := range d.Gains {
			for _, s := range g.OnTakeHitAfter {
				at, ok := u.commits[s]
				key := fmt.Sprintf("%s/%d/%s/%d", d.ID, gi, s, at)
				if !ok || t < at || t-at > g.Window || u.windowUsed[key] {
					continue
				}
				u.windowUsed[key] = true
				r.addStacks(d, u, u, s, 1, t)
			}
		}
	}
}

// cooldownRules reduces remaining cooldowns on qualifying hits.
func (r *runState) cooldownRules(u, target *unit, skillID build.SkillID, t num.Millis) {
	for i, cr := range u.c.Mechanics.Cooldowns {
		if cr.OnHit != skillID || (cr.RequireTarget != "" && !r.res.has(u, target, cr.RequireTarget, t)) {
			continue
		}
		if last, ok := u.cdrFired[i]; ok && t < last+cr.ICD {
			continue
		}
		u.cdrFired[i] = t
		u.cooldowns[cr.Reduce] = max(u.cooldowns[cr.Reduce]-cr.Amount, t)
	}
}

// trigger evaluates the combatant's triggers on a root hit (05 §8.1);
// derived hits are depth 1 and trigger nothing further.
func (r *runState) trigger(u, target *unit, hit combat.HitResult, t num.Millis) error {
	if len(u.c.Triggers) == 0 {
		return nil
	}
	kinds := []string{combat.TriggerOnHit}
	if hit.Critical {
		kinds = append(kinds, combat.TriggerOnCrit)
	}
	for _, k := range kinds {
		fired, dropped, st, err := combat.EvaluateTriggers(r.p.Combat, u.triggers, combat.TriggerEvent{RootID: r.hitSeq, Depth: 0, Kind: k, Target: target.c.ID, At: t}, u.c.Triggers)
		if err != nil {
			return err
		}
		u.triggers = st
		for _, d := range dropped {
			r.emit(Event{At: t, Kind: EventHit, Source: u.c.ID, Target: target.c.ID, Skill: build.SkillID(d.TriggerID), Note: "dropped:" + d.Reason})
		}
		for _, f := range fired {
			eff, ok := u.c.Mechanics.effect(f.EffectID)
			if !ok || target.dead {
				continue
			}
			if _, _, err := r.deal(damageInput{from: u, to: target, skill: build.SkillID(f.EffectID), coef: eff.Coefficient, canCrit: true, depth: 1}, t); err != nil {
				return err
			}
		}
	}
	return nil
}

// periodic resolves resource ticks (毒蚀): stacks × coefficient every
// TickInterval, no crit, never blocked (05 §8).
func (r *runState) periodic(t num.Millis) error {
	for _, u := range r.units {
		if u.dead {
			continue
		}
		for _, d := range u.c.Mechanics.Resources {
			if d.TickInterval <= 0 || t == 0 || t%d.TickInterval != 0 {
				continue
			}
			for _, tgt := range r.units {
				if tgt.c.Side == u.c.Side || tgt.dead {
					continue
				}
				n := r.res.stacks(d, u, tgt, t)
				if n == 0 {
					continue
				}
				if _, _, err := r.deal(damageInput{from: u, to: tgt, skill: build.SkillID(d.ID), coef: d.TickCoefPerStack * num.RatioFP(n)}, t); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// control applies one control effect of a hit and interrupts a windup.
func (r *runState) control(h pendingHit, statusID string, t num.Millis) error {
	res, st, err := combat.ApplyControl(r.p.Combat, combat.ControlInput{
		StatusID: statusID, Base: h.c.Duration, Tenacity: num.BPS(stat(&h.to.snap, attr.StatTenacity)), At: t,
	}, h.to.ctl)
	if err != nil {
		return err
	}
	h.to.ctl = st
	r.emit(Event{At: t, Kind: EventControl, Source: h.from.c.ID, Target: h.to.c.ID, Skill: h.c.SkillID, Note: statusID + ":" + res.Reason, Control: res})
	if res.Applied && res.Duration > 0 {
		h.from.bd.ControlApplied += res.Duration
		h.to.stunned = max(h.to.stunned, t+res.Duration)
	}
	if res.InterruptPower == 0 {
		return nil
	}
	kept := h.to.casts[:0]
	for _, cs := range h.to.casts {
		if cs.basic || !r.interrupt(h, cs, res.InterruptPower, t) {
			kept = append(kept, cs)
		}
	}
	h.to.casts = kept
	return nil
}

// interrupt judges one cast and settles its mana and cooldown (05 §7.0).
func (r *runState) interrupt(h pendingHit, cs *cast, power int, t num.Millis) bool {
	ir, err := combat.Interrupt(r.p.Combat, combat.InterruptInput{
		Phase: phaseOf(cs), Interruptible: cs.c.Interruptible, InterruptImmune: cs.c.InterruptImmune,
		CastStability: cs.c.CastStability, Power: power, Cost: cs.c.Cost, BaseCooldown: cs.c.Cooldown,
	})
	if err != nil || !ir.Interrupted {
		return false
	}
	h.to.mp -= ir.MPCost * mpScale
	h.to.bd.ResourceSpent += ir.MPCost
	h.to.cooldowns[cs.c.SkillID] = t + ir.Cooldown
	r.emit(Event{At: t, Kind: EventInterrupt, Source: h.to.c.ID, Target: h.from.c.ID, Skill: cs.c.SkillID, Note: ir.Reason})
	return true
}
