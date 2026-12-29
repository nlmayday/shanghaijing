package wanling

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// pounce is 灵兽扑袭 (wly_a1, 04 §8.2): the generic hit within range_m (the
// beast spirit is presentation, no entity). Under 契兽诀筑基 (04 §8.3) a hit
// on a target carrying the node row's status (兽印) adds the node row to
// that hit's output group (rule D6, DAMAGE_BONUS) and refreshes the mark
// once; an unmarked target gets neither (DEC-2026-089: 扑袭只刷新已带兽印
// 目标).
type pounce struct{ api.BaseSkill }

var _ api.SkillBehavior = pounce{}

// OnHit implements api.SkillBehavior.
func (pounce) OnHit(ctx api.Context, _ api.Cast, target api.EntityID) error {
	node, ok := ctx.Effect(nodeQiZhuji)
	if !ok {
		return fmt.Errorf("wanling: unknown effect %s", nodeQiZhuji)
	}
	if !ctx.HasEffect(ctx.Self(), nodeQiZhuji) || ctx.Stacks(target, node.Status) == 0 {
		if _, err := ctx.SettleDefault(target); err != nil {
			return fmt.Errorf("wanling: pounce on %d: %w", target, err)
		}
		return nil
	}
	if _, err := ctx.SettleDefault(target, api.HitMod{Effect: nodeQiZhuji, Use: api.ModDamageBonus}); err != nil {
		return fmt.Errorf("wanling: pounce on marked %d: %w", target, err)
	}
	if !ctx.Alive(target) {
		return nil
	}
	if _, err := ctx.RefreshStatus(target, node.Status); err != nil {
		return fmt.Errorf("wanling: pounce refresh %s on %d: %w", node.Status, target, err)
	}
	return nil
}

// windStep is 御风步 (wly_a3, 04 §8.2): the kernel's DASH (movement_rule,
// DEC-2026-141②), refused while the tamer is rooted. Under 御风诀炼气 (04
// §8.3) the tamer gets the node row (its status and stat, for its
// duration) once the dash is done, at the commit after the kernel's move;
// the windup is not touched.
type windStep struct{ api.BaseSkill }

var _ api.SkillBehavior = windStep{}

// Validate implements api.SkillBehavior.
func (windStep) Validate(ctx api.Context, _ api.Cast) error {
	if ctx.HasTag(ctx.Self(), tagRooted) {
		return api.Reject(api.RejectConditionUnmet, "rooted: 御风步 is unusable")
	}
	return nil
}

// OnCommit implements api.SkillBehavior.
func (windStep) OnCommit(ctx api.Context, _ api.Cast) error {
	if !ctx.HasEffect(ctx.Self(), nodeFengLianqi) {
		return nil
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: ctx.Self(), Effect: nodeFengLianqi}); err != nil {
		return fmt.Errorf("wanling: %s: %w", nodeFengLianqi, err)
	}
	return nil
}

// strikes is 万灵同契 (wly_q2, 04 §8.2; 总指挥裁定 ISS-374): only a target
// carrying the strike row's status (兽印) can be chosen (else refused with
// TARGET_NOT_MARKED, nothing spent); the mark is only the start condition.
// The first strike is the cast's own hit at the end of the windup, the
// other flat_value−1 follow every tick_interval_ms (Context.FollowUp): each
// its own pass through the pipeline, none a root event, cancelled when the
// target is lost.
type strikes struct{ api.BaseSkill }

var _ api.SkillBehavior = strikes{}

// Validate implements api.SkillBehavior.
func (strikes) Validate(ctx api.Context, c api.Cast) error {
	row, ok := ctx.Effect(rowStrikes)
	if !ok {
		return fmt.Errorf("wanling: unknown effect %s", rowStrikes)
	}
	if ctx.Stacks(c.Target, row.Status) == 0 {
		return api.Reject(api.RejectTargetNotMarked, "万灵同契 needs a marked target")
	}
	return nil
}

// OnHit implements api.SkillBehavior.
func (strikes) OnHit(ctx api.Context, _ api.Cast, target api.EntityID) error {
	row, ok := ctx.Effect(rowStrikes)
	if !ok {
		return fmt.Errorf("wanling: unknown effect %s", rowStrikes)
	}
	if _, err := ctx.SettleDefault(target); err != nil {
		return fmt.Errorf("wanling: strike 1 on %d: %w", target, err)
	}
	for k := int64(1); k < row.Flat && ctx.Alive(target); k++ {
		if err := ctx.FollowUp(target, row.TickInterval*num.Millis(k)); err != nil {
			return fmt.Errorf("wanling: strike %d on %d: %w", k+1, target, err)
		}
	}
	return nil
}

// field is 风缚场 (wly_f1, 04 §8.2): the ground area (damage ticks from one
// interval after the commit) and its slow aura are the kernel's commit
// effects; the skill row itself settles nothing at the commit (the
// timeline's folded field damage is not a hit).
type field struct{ api.BaseSkill }

var _ api.SkillBehavior = field{}

// OnHit implements api.SkillBehavior.
func (field) OnHit(api.Context, api.Cast, api.EntityID) error { return nil }
