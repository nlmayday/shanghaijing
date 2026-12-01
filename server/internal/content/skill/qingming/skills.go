package qingming

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// mechanism is the behaviour of a skill whose rows carry single-hit
// mechanisms (万剑横扫, 断岳, 追魂剑, 剑气回环). It reads the skill's
// apply_effect_ids and acts by each row's handler, with the meaning the
// timeline binding gives them (02_requirements/04 §5.2, §5.3; rule D6):
//
//   - require_target_status: the target must carry the row's status from
//     the caster, else the cast is refused (CONDITION_UNMET);
//   - consume_target_status_bonus: a target carrying the status loses all
//     of it and the hit takes the row as a DAMAGE_BONUS modifier;
//   - without_status_factor: a caster without the status settles with the
//     row as a FACTOR; with it, the cast consumes every layer when it ends
//     (read once per cast, as the timeline reads the caster's own resource
//     at its first target);
//   - single_target_factor: a cast that selected one target settles with
//     the row as a FACTOR.
//
// Consumption and status modifiers come first, the single-target factor
// last, the order the timeline kernel applies them in.
type mechanism struct{ api.BaseSkill }

var _ api.SkillBehavior = mechanism{}

// Validate implements api.SkillBehavior.
func (mechanism) Validate(ctx api.Context, c api.Cast) error {
	return eachRow(ctx, c.Skill, func(id api.EffectID, e api.EffectDef) error {
		if e.Handler != handlerRequireStatus {
			return nil
		}
		n, err := ownStacks(ctx, c.Target, e.Status)
		if err != nil {
			return err
		}
		if n < 1 {
			return api.Reject(api.RejectConditionUnmet, fmt.Sprintf("%s needs %s on the target (%s)", c.Skill, e.Status, id))
		}
		return nil
	})
}

// OnHit implements api.SkillBehavior: the generic settlement with this
// hit's modifiers.
func (mechanism) OnHit(ctx api.Context, c api.Cast, target api.EntityID) error {
	var buf [maxMods]api.HitMod
	mods := buf[:0]
	err := eachRow(ctx, c.Skill, func(id api.EffectID, e api.EffectDef) error {
		switch e.Handler {
		case handlerWithoutFactor:
			n, err := ownStacks(ctx, c.Caster, e.Status)
			if err != nil {
				return err
			}
			if n < 1 {
				mods = append(mods, api.HitMod{Effect: id, Use: api.ModFactor})
			}
		case handlerConsumeBonus:
			n, err := ownStacks(ctx, target, e.Status)
			if err != nil || n < 1 {
				return err
			}
			if _, err := ctx.AddSchoolResource(target, e.Status, -n); err != nil {
				return fmt.Errorf("qingming: %s consumes %s: %w", c.Skill, e.Status, err)
			}
			mods = append(mods, api.HitMod{Effect: id, Use: api.ModDamageBonus})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if c.Selected <= 1 {
		err = eachRow(ctx, c.Skill, func(id api.EffectID, e api.EffectDef) error {
			if e.Handler == handlerSingleTarget {
				mods = append(mods, api.HitMod{Effect: id, Use: api.ModFactor})
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if _, err := ctx.SettleDefault(target, mods...); err != nil {
		return fmt.Errorf("qingming: %s on %d: %w", c.Skill, target, err)
	}
	return nil
}

// OnEnd implements api.SkillBehavior: a completed cast that hit consumes
// the caster's layers of its without_status_factor rows. The kernel gives
// OnEnd no error path; a failed consumption leaves the layers, which the
// next cast reads again.
func (mechanism) OnEnd(ctx api.Context, c api.Cast, o api.CastOutcome) {
	if o != api.CastCompleted || c.Selected == 0 {
		return
	}
	_ = eachRow(ctx, c.Skill, func(_ api.EffectID, e api.EffectDef) error {
		if e.Handler != handlerWithoutFactor {
			return nil
		}
		n, err := ownStacks(ctx, c.Caster, e.Status)
		if err != nil || n < 1 {
			return err
		}
		_, err = ctx.AddSchoolResource(c.Caster, e.Status, -n)
		return err
	})
}

// field is the behaviour of a ground-field skill (青冥剑阵): its damage is
// the ground zone the kernel spawns at the commit from the field row; the
// skill row itself (coefficient 0) settles nothing on the targets under
// the warning, as in the timeline kernel (no hit without a coefficient).
type field struct{ api.BaseSkill }

var _ api.SkillBehavior = field{}

// OnHit implements api.SkillBehavior.
func (field) OnHit(api.Context, api.Cast, api.EntityID) error { return nil }

// eachRow calls fn for each effects row the skill applies, in order.
func eachRow(ctx api.Context, skill api.SkillID, fn func(api.EffectID, api.EffectDef) error) error {
	sk, ok := ctx.Skill(skill)
	if !ok {
		return fmt.Errorf("qingming: unknown skill %s", skill)
	}
	for _, id := range sk.ApplyEffects {
		e, ok := ctx.Effect(id)
		if !ok {
			return fmt.Errorf("qingming: skill %s: unknown effect %s", skill, id)
		}
		if err := fn(id, e); err != nil {
			return err
		}
	}
	return nil
}

// ownStacks is the layers of school resource s that Self applied on e (a
// zero change reads the count without touching it).
func ownStacks(ctx api.Context, e api.EntityID, s api.StatusID) (int, error) {
	n, err := ctx.AddSchoolResource(e, s, 0)
	if err != nil {
		return 0, fmt.Errorf("qingming: read %s on %d: %w", s, e, err)
	}
	return n, nil
}
