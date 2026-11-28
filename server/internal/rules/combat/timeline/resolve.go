package timeline

import (
	"fmt"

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
	ordinal  int  // target order within a multi-target cast (lifesteal efficiency, 05 §6.3)
}

// deal resolves one direct hit through combat.ResolveHit, applies it and
// records it; it returns the HP lost. DOT ticks enter through
// combat.DotTick (periodic) and share land.
func (r *runState) deal(in damageInput, t num.Millis) (combat.HitResult, int64, error) {
	hit, err := r.roll(in)
	if err != nil {
		return combat.HitResult{}, 0, err
	}
	loss, err := r.land(in, hit, t)
	return hit, loss, err
}

// roll resolves one direct hit through combat.ResolveHit against the
// current panels without applying it.
func (r *runState) roll(in damageInput) (combat.HitResult, error) {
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
		return combat.HitResult{}, fmt.Errorf("timeline: hit %s→%s: %w", in.from.c.ID, in.to.c.ID, err)
	}
	return hit, nil
}

// land applies a resolved hit (combat.ApplyDamage), records it and runs the
// take-hit gains and lifesteal; it returns the HP lost.
func (r *runState) land(in damageInput, hit combat.HitResult, t num.Millis) (int64, error) {
	dmg, err := combat.ApplyDamage(r.p.Combat, hit, combat.TargetState{HP: in.to.hp, Shields: in.to.shields})
	if err != nil {
		return 0, err
	}
	in.to.hp, in.to.shields = dmg.Target.HP, dmg.Target.Shields
	if in.to.c.Undying && in.to.hp <= 0 {
		in.to.hp = stat(&in.to.snap, attr.StatHPMax) // never falls: refilled (one-way kill time)
	}
	in.from.bd.TotalDamage += dmg.HPDamage
	in.from.bd.DamageBySource[string(in.skill)] += dmg.HPDamage
	r.emit(Event{At: t, Kind: EventHit, Source: in.from.c.ID, Target: in.to.c.ID, Skill: in.skill, Hit: hit, Damage: dmg})
	if dmg.HPDamage > 0 {
		if err := r.takeHit(in.to, t); err != nil {
			return 0, err
		}
		if err := r.whileBuffGains(in.to, dmg.HPDamage, t); err != nil {
			return 0, err
		}
		if in.steal {
			if err := r.lifesteal(in, dmg.HPDamage, t); err != nil {
				return 0, err
			}
		}
	}
	return dmg.HPDamage, nil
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
		Attacker: u.snap, Scene: r.sc.Scene, HPLoss: loss, Basic: in.basic, Authorised: !in.basic, TargetOrdinal: in.ordinal,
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

// staged is one committed hit of a step on its way through resolveStep.
type staged struct {
	h      pendingHit
	in     damageInput
	hit    combat.HitResult
	damage bool // the hit deals damage (coefficient or flat value)
}

// resolveStep resolves the hits committed in one step simultaneously, so
// that the outcome does not depend on side or entity ID (DEC-2026-098):
// every phase runs over all the step's hits before the next starts —
//
//  1. mechanic modifiers and consumption (each hit reads the statuses as
//     they stood when the step's hits began, less what earlier hits of the
//     step consumed: a status gained from a hit of this step is never
//     consumed by another hit of the same step);
//  2. combat.ResolveHit against the panels before any of the step's hits
//     landed;
//  3. ApplyDamage, take-hit gains and lifesteal (05 §4.4 up to 死亡);
//  4. resource gains, cooldown rules and triggers (派生效果);
//  5. controls, target buffs and self buffs.
//
// Within a phase hits keep their commit order; no phase reads what another
// hit of the same phase wrote, except shields and HP of a shared target,
// whose totals do not depend on that order.
func (r *runState) resolveStep(hits []pendingHit, t num.Millis) error {
	st := make([]staged, 0, len(hits))
	for _, h := range hits {
		if h.to.dead {
			continue
		}
		s := staged{h: h, damage: h.c.Coefficient != 0 || h.c.FlatValue != 0}
		if s.damage {
			in, err := r.prepare(h, t)
			if err != nil {
				return err
			}
			s.in = in
		}
		st = append(st, s)
	}
	for i := range st {
		if st[i].damage {
			hit, err := r.roll(st[i].in)
			if err != nil {
				return err
			}
			st[i].hit = hit
		}
	}
	for _, s := range st {
		if s.damage {
			if _, err := r.land(s.in, s.hit, t); err != nil {
				return err
			}
		}
	}
	for _, s := range st {
		if s.damage {
			if err := r.afterHit(s, t); err != nil {
				return err
			}
		}
	}
	for _, s := range st {
		if err := r.effects(s.h, t); err != nil {
			return err
		}
	}
	return nil
}

// prepare applies the mechanic modifiers and consumption of one hit and
// returns its damage input.
func (r *runState) prepare(h pendingHit, t num.Millis) (damageInput, error) {
	mods, err := r.mods(h, t)
	if err != nil {
		return damageInput{}, err
	}
	coef := h.c.Coefficient
	if mods.coef != 0 {
		coef = mods.coef
	}
	coef, _ = coef.Mul(mods.factor, num.Floor)
	return damageInput{from: h.from, to: h.to, skill: h.c.SkillID, coef: coef, flat: h.c.FlatValue,
		group: mods.group, canCrit: true, block: h.c.Blockable, basic: h.c.Route == skill.RouteBasic, steal: true, ordinal: h.ordinal}, nil
}

// afterHit runs the resource gains, cooldown rules and triggers of a
// landed hit.
func (r *runState) afterHit(s staged, t num.Millis) error {
	h := s.h
	if err := r.gain(h.from, h.to, h.c.SkillID, t); err != nil {
		return err
	}
	r.cooldownRules(h.from, h.to, h.c.SkillID, t)
	return r.trigger(h.from, h.to, s.hit, t)
}

// effects applies a hit's controls, target buffs and (at its first target)
// the caster's on-hit buffs.
func (r *runState) effects(h pendingHit, t num.Millis) error {
	for _, id := range h.c.ApplyEffectIDs {
		if err := r.control(h, id, t); err != nil {
			return err
		}
	}
	if err := r.targetBuffs(h.from, h.to, h.c.SkillID, t); err != nil {
		return err
	}
	if h.ordinal == 0 {
		return r.selfBuffs(h.from, h.c.SkillID, true, t)
	}
	return nil
}

// mods applies the consume rules, skill modifiers and distance bands of a
// hit (consuming statuses through the kernel as it goes).
func (r *runState) mods(h pendingHit, t num.Millis) (hitMods, error) {
	m := hitMods{factor: num.RatioOne}
	mech := h.from.c.Mechanics
	for i, d := range mech.Resources {
		for _, cr := range d.Consumes {
			if cr.Skill != h.c.SkillID {
				continue
			}
			n, later := r.stacks(h.from, i, h.to), false
			if !d.OnTarget && h.cast != nil {
				// the caster's own resource is read once per cast, at its first target
				if v, ok := h.cast.ownStacks[i]; ok && h.ordinal > 0 {
					n, later = v, true
				}
				h.cast.ownStacks[i] = n
			}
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
			if cr.Mode == ConsumeAll && !later && !(d.OnTarget && r.assumed[d.Status]) {
				if err := r.consume(h.from, i, h.to, h.c.SkillID, n, t); err != nil {
					return hitMods{}, err
				}
			}
		}
	}
	sm := mech.skillMod(h.c.SkillID)
	m.group += int64(sm.Group)
	if h.count <= 1 {
		m.scale(sm.SingleTarget) // the cast hit a single target (04 §5.2)
	}
	for _, b := range mech.Distance {
		if r.sc.Distance >= b.Min && r.sc.Distance <= b.Max {
			m.scale(b.Factor)
		}
	}
	return m, nil
}

// cooldownRules reduces remaining cooldowns on qualifying hits.
func (r *runState) cooldownRules(u, target *unit, skillID build.SkillID, t num.Millis) {
	for i, cr := range u.c.Mechanics.Cooldowns {
		if cr.OnHit != skillID || (cr.RequireTarget != "" && !r.has(u, target, cr.RequireTarget)) {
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

// control applies one control effect of a hit and interrupts a windup.
// Only a hard control (dictionary category HARD_CC) stops the target from
// acting (05 §7.0.1); every applied control counts as control applied.
func (r *runState) control(h pendingHit, statusID string, t num.Millis) error {
	res, st, err := combat.ApplyControl(r.p.Combat, combat.ControlInput{
		StatusID: statusID, Base: h.c.Duration, Tenacity: num.BPS(stat(&h.to.snap, attr.StatTenacity)), At: t,
		SuperArmor: r.superArmor(h.to),
	}, h.to.ctl)
	if err != nil {
		return err
	}
	h.to.ctl = st
	r.emit(Event{At: t, Kind: EventControl, Source: h.from.c.ID, Target: h.to.c.ID, Skill: h.c.SkillID, Note: statusID + ":" + res.Reason, Control: res})
	if res.Applied && res.Duration > 0 {
		h.from.bd.ControlApplied += res.Duration
		def, err := combat.LookupStatus(r.p.Combat, statusID)
		if err != nil {
			return err
		}
		if def.Category == combat.CategoryHardCC {
			h.to.stunned = max(h.to.stunned, t+res.Duration)
		}
	}
	if res.InterruptPower == 0 {
		return nil
	}
	kept := h.to.casts[:0]
	for _, cs := range h.to.casts {
		if cs.basic {
			kept = append(kept, cs)
			continue
		}
		stopped, err := r.interrupt(h, cs, res.InterruptPower, t)
		if err != nil {
			return err
		}
		if !stopped {
			kept = append(kept, cs)
		}
	}
	h.to.casts = kept
	return nil
}

// interrupt judges one cast and settles its mana and cooldown (05 §7.0); a
// failed judgement is returned, never read as "not interrupted".
func (r *runState) interrupt(h pendingHit, cs *cast, power int, t num.Millis) (bool, error) {
	in := combat.InterruptInput{
		Phase: phaseOf(cs), Interruptible: cs.c.Interruptible, InterruptImmune: cs.c.InterruptImmune,
		CastStability: cs.c.CastStability, Power: power, Cost: cs.c.Cost, BaseCooldown: cs.c.Cooldown,
	}
	if o, ok := interruptRule(h.to.c, cs.c.SkillID); ok {
		in.OverrideOnInterrupt, in.MPCostRatio, in.CooldownRatio = true, o.MPCost, o.Cooldown
	}
	ir, err := combat.Interrupt(r.p.Combat, in)
	if err != nil {
		return false, fmt.Errorf("timeline: interrupt %s of %s: %w", cs.c.SkillID, h.to.c.ID, err)
	}
	if !ir.Interrupted {
		return false, nil
	}
	h.to.mp -= ir.MPCost * mpScale
	h.to.bd.ResourceSpent += ir.MPCost
	h.to.cooldowns[cs.c.SkillID] = t + ir.Cooldown
	r.emit(Event{At: t, Kind: EventInterrupt, Source: h.to.c.ID, Target: h.from.c.ID, Skill: cs.c.SkillID, Note: ir.Reason})
	return true, nil
}
