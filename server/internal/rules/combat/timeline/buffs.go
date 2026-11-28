package timeline

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Buffs and debuffs are status instances in the holder's effect container
// (architecture §6). Attribute buffs reach the settlement only as combat
// sources of the holder's aggregation (rule D3 way 1): every change of the
// container re-aggregates the holder's snapshot (rule A1, attr.
// WithCombatSources); tag statuses such as super armor are read at fixed
// checkpoints (way 3). No buff touches a damage, heal or shield number.

// validateBuffs checks the buffs and node rules against the dictionary.
func (m Mechanics) validateBuffs(p combat.Params) error {
	for _, b := range m.Buffs {
		if b.ID == "" || b.Skill == "" {
			return fmt.Errorf("%w: buff without ID or skill", ErrInvalid)
		}
		if _, err := combat.LookupStatus(p, b.Status); err != nil {
			return fmt.Errorf("timeline: buff %q: %w", b.ID, err)
		}
		if _, ok := b.Stat.Index(); b.Stat != "" && !ok {
			return fmt.Errorf("%w: buff %q: unknown stat %q", ErrInvalid, b.ID, b.Stat)
		}
	}
	for _, s := range m.Shields {
		if (s.Skill == "") == (s.AfterBuff == "") || s.MaxHP <= 0 {
			return fmt.Errorf("%w: node shield needs exactly one of skill and after_buff, and a share of max HP", ErrInvalid)
		}
	}
	return nil
}

func (r *runState) unitByID(id string) *unit {
	for _, u := range r.units {
		if u.c.ID == id {
			return u
		}
	}
	return nil
}

// buffDef returns the definition of a buff instance from its owner.
func (r *runState) buffDef(s combat.ActiveStatus) (BuffDef, bool) {
	if s.Effect == "" {
		return BuffDef{}, false
	}
	o := r.unitByID(s.Source)
	if o == nil {
		return BuffDef{}, false
	}
	i := slices.IndexFunc(o.c.Mechanics.Buffs, func(b BuffDef) bool { return b.ID == s.Effect })
	if i < 0 {
		return BuffDef{}, false
	}
	return o.c.Mechanics.Buffs[i], true
}

// applyBuff puts owner's buff b on holder through combat.StackStatus and
// re-aggregates the holder. The value is the magnitude; a self-applied
// buff flagged PVPSelfScale takes the PVP self-effect scale in player
// combat (05 §6.5, 04 §6.2).
func (r *runState) applyBuff(owner, holder *unit, b BuffDef, t num.Millis) error {
	v := max(b.Value, -b.Value)
	if b.PVPSelfScale && holder == owner && r.pvp() {
		var err error
		if v, err = r.p.Combat.Heal.PVPSelfEffect.Apply(v, num.Floor); err != nil {
			return err
		}
	}
	expires := never
	if b.Duration > 0 {
		expires = t + b.Duration
	}
	out, err := combat.StackStatus(r.p.Combat, holder.statuses, combat.ActiveStatus{
		StatusID: b.Status, Effect: b.ID, Source: owner.c.ID, Value: v, ExpiresAt: expires, CreatedEvent: r.hitSeq,
	})
	if err != nil {
		return fmt.Errorf("timeline: buff %s on %s: %w", b.ID, holder.c.ID, err)
	}
	holder.statuses = out
	r.emit(Event{At: t, Kind: EventStatus, Source: owner.c.ID, Target: holder.c.ID, Skill: b.Skill, Note: fmt.Sprintf("%s:%d", b.ID, v)})
	return r.rebuild(holder)
}

// rebuild re-aggregates u's snapshot from its base and the attribute buffs
// it holds (rule A1: the whole snapshot is replaced, never adjusted).
func (r *runState) rebuild(u *unit) error {
	var src []attr.Source
	for _, s := range u.statuses {
		b, ok := r.buffDef(s)
		if !ok || b.Stat == "" {
			continue
		}
		raw, kind := s.Value, b.Kind
		if b.Value < 0 {
			raw = -raw
		}
		if kind == 0 {
			kind = attr.KindFixed
		}
		src = append(src, attr.Source{ID: attr.SourceID(b.ID + "@" + s.Source), Group: attr.Group(b.ID), Stat: b.Stat,
			Kind: kind, Layer: attr.LayerCombat, Raw: raw})
	}
	u.rebuilds++
	if len(src) == 0 {
		u.snap = u.plain
	} else {
		snap, err := attr.WithCombatSources(r.p.Attr, u.base, src, attr.Context{Conditions: r.sc.Conditions})
		if err != nil {
			return fmt.Errorf("timeline: re-aggregate %s: %w", u.c.ID, err)
		}
		u.snap = snap
	}
	u.snap.PanelVersion = u.plain.PanelVersion + u.rebuilds
	u.hp = attr.FollowMax(u.hp, stat(&u.snap, attr.StatHPMax))
	return nil
}

// selfBuffs applies the buffs a commit of skillID puts on its caster.
func (r *runState) selfBuffs(u *unit, skillID build.SkillID, onHit bool, t num.Millis) error {
	for _, b := range u.c.Mechanics.Buffs {
		if b.Skill == skillID && !b.OnTarget && b.OnHit == onHit {
			if err := r.applyBuff(u, u, b, t); err != nil {
				return err
			}
		}
	}
	return nil
}

// targetBuffs applies the buffs a hit of skillID puts on its target.
func (r *runState) targetBuffs(u, target *unit, skillID build.SkillID, t num.Millis) error {
	for _, b := range u.c.Mechanics.Buffs {
		if b.Skill != skillID || !b.OnTarget || (b.RequireTarget != "" && !r.has(u, target, b.RequireTarget)) {
			continue
		}
		if err := r.applyBuff(u, target, b, t); err != nil {
			return err
		}
	}
	return nil
}

func hasTargetBuffs(c *Combatant, skillID build.SkillID) bool {
	return slices.ContainsFunc(c.Mechanics.Buffs, func(b BuffDef) bool { return b.Skill == skillID && (b.OnTarget || b.OnHit) })
}

// superArmor reports whether u holds a SUPER_ARMOR status (05 §7.1).
func (r *runState) superArmor(u *unit) bool {
	for _, s := range u.statuses {
		if def, err := combat.LookupStatus(r.p.Combat, s.StatusID); err == nil && def.Category == combat.CategorySuperArmor {
			return true
		}
	}
	return false
}

// holdsBuff reports whether u carries its own buff effectID.
func holdsBuff(u *unit, effectID string) bool {
	return slices.ContainsFunc(u.statuses, func(s combat.ActiveStatus) bool { return s.Effect == effectID && s.Source == u.c.ID })
}

// endBuffs re-aggregates the units whose buffs ended and grants the node
// shields that follow a buff's end (ShieldRule.AfterBuff).
func (r *runState) endBuffs(u *unit, before []combat.ActiveStatus, t num.Millis) error {
	var ended []string
	for _, s := range before {
		if s.Effect != "" && !slices.Contains(u.statuses, s) {
			ended = append(ended, s.Effect)
		}
	}
	if len(ended) == 0 {
		return nil
	}
	if err := r.rebuild(u); err != nil {
		return err
	}
	for i, sr := range u.c.Mechanics.Shields {
		if sr.AfterBuff == "" || !slices.Contains(ended, sr.AfterBuff) {
			continue
		}
		if err := r.afterBuffShield(u, i, sr, t); err != nil {
			return err
		}
	}
	return nil
}

func (r *runState) afterBuffShield(u *unit, i int, sr ShieldRule, t num.Millis) error {
	if sr.Consume != "" {
		k := slices.IndexFunc(u.c.Mechanics.Resources, func(d ResourceDef) bool { return d.Status == sr.Consume && !d.OnTarget })
		if k < 0 || r.stacks(u, k, u) == 0 {
			return nil
		}
		if err := r.consume(u, k, u, "", r.stacks(u, k, u), t); err != nil {
			return err
		}
	}
	return r.nodeShield(u, i, sr, t)
}

// castShields grants the node shields of a commit hitting n targets.
func (r *runState) castShields(u *unit, skillID build.SkillID, n int, t num.Millis) error {
	for i, sr := range u.c.Mechanics.Shields {
		if sr.Skill == skillID && n >= max(sr.MinTargets, 1) {
			if err := r.nodeShield(u, i, sr, t); err != nil {
				return err
			}
		}
	}
	return nil
}

// nodeShield resolves a node's self shield through combat.ResolveShield
// (05 §6.2, §6.5), at most once per ICD.
func (r *runState) nodeShield(u *unit, i int, sr ShieldRule, t num.Millis) error {
	key := fmt.Sprintf("shield/%d", i)
	if last, ok := u.nodeFired[key]; ok && sr.ICD > 0 && t < last+sr.ICD {
		return nil
	}
	u.nodeFired[key] = t
	var expires num.Millis
	if sr.Duration > 0 {
		expires = t + sr.Duration
	}
	res, st, err := combat.ResolveShield(r.p.Combat, combat.ShieldInput{
		Caster: u.snap, Target: u.snap, Scene: r.sc.Scene, MaxHPRatio: sr.MaxHP, Kind: key,
		ID: fmt.Sprintf("%s@%d", key, t), ExpiresAt: expires, SelfCast: true, CasterInPVPCombat: r.pvp(),
	}, combat.TargetState{HP: u.hp, Shields: u.shields})
	if err != nil {
		return err
	}
	u.shields = st.Shields
	r.emit(Event{At: t, Kind: EventShield, Source: u.c.ID, Target: u.c.ID, Skill: build.SkillID(key), Shield: res})
	return nil
}

// refundMana restores the node mana of a consumption of n stacks of status.
func (r *runState) refundMana(u *unit, status string, n int, t num.Millis) error {
	for i, rr := range u.c.Mechanics.ManaRefunds {
		if rr.Status != status || n < max(rr.MinStacks, 1) {
			continue
		}
		key := fmt.Sprintf("mana/%d", i)
		if last, ok := u.nodeFired[key]; ok && rr.ICD > 0 && t < last+rr.ICD {
			continue
		}
		u.nodeFired[key] = t
		amt, err := rr.MaxMP.Apply(stat(&u.snap, attr.StatMPMax), num.Floor)
		if err != nil {
			return err
		}
		gain := min(amt*mpScale, u.mpMax-u.mp)
		u.mp += gain
		r.emit(Event{At: t, Kind: EventMana, Source: u.c.ID, Target: u.c.ID, Skill: build.SkillID(key), Note: fmt.Sprintf("mp:+%d", gain/mpScale)})
	}
	return nil
}

// whileBuffGains adds the take-hit stacks granted while a buff lasts.
func (r *runState) whileBuffGains(u *unit, loss int64, t num.Millis) error {
	hpMax := stat(&u.snap, attr.StatHPMax)
	for i, d := range u.c.Mechanics.Resources {
		for _, g := range d.Gains {
			if g.WhileBuff == "" || !holdsBuff(u, g.WhileBuff) {
				continue
			}
			lhs, ok1 := num.MulChecked(loss, num.BPSScale)
			rhs, ok2 := num.MulChecked(hpMax, int64(g.MinDamage))
			if !ok1 || !ok2 {
				return fmt.Errorf("%w: take-hit threshold overflow", ErrInvalid)
			}
			if lhs > rhs {
				if err := r.addStacks(u, i, u, build.SkillID(g.WhileBuff), 1, t); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// interruptRule returns the node's on-interrupt override of a skill.
func interruptRule(c *Combatant, id build.SkillID) (InterruptRule, bool) {
	i := slices.IndexFunc(c.Mechanics.Interrupts, func(x InterruptRule) bool { return x.Skill == id })
	if i < 0 {
		return InterruptRule{}, false
	}
	return c.Mechanics.Interrupts[i], true
}
