package baicao

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// rejuvenation is 回春术 (bcd_a2, 04 §7.2): the kernel heals the resolved
// friendly target (the caster for target 0) at the commit through the
// healing pipeline (禁疗, scene efficiency, the five-second budget;
// ISS-352); the module then lands the normal cleanse row on it, so the
// heal is settled before a 禁疗 is cleansed. The cleanse picks one normally
// cleansable status by the kernel's fixed order (05 §7.0.1).
type rejuvenation struct{ api.BaseSkill }

var _ api.SkillBehavior = rejuvenation{}

// OnCommit implements api.SkillBehavior.
func (rejuvenation) OnCommit(ctx api.Context, c api.Cast) error {
	target := c.Target
	if target == 0 {
		target = ctx.Self()
	}
	if !ctx.Alive(target) {
		return nil
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: target, Effect: rowCleanse}); err != nil {
		return fmt.Errorf("baicao: 回春术 cleanse on %d: %w", target, err)
	}
	return nil
}

// seal is 封脉术 (bcd_a3, 04 §7.2): the generic hit and its 禁疗 row.
// Under 毒经筑基 (04 §7.3) a target carrying the node's status (毒蚀) at
// the hit gets, instead of the plain 禁疗, the raised 禁疗 row (same
// duration: the node does not extend it); the skill row's damage is
// settled alone (Context.Damage), so only one 禁疗 lands and one normal
// cleanse removes it.
type seal struct{ api.BaseSkill }

var _ api.SkillBehavior = seal{}

// OnHit implements api.SkillBehavior.
func (seal) OnHit(ctx api.Context, c api.Cast, target api.EntityID) error {
	node, ok := ctx.Effect(nodeDuZhuji)
	if !ok {
		return fmt.Errorf("baicao: unknown effect %s", nodeDuZhuji)
	}
	if !ctx.HasEffect(ctx.Self(), nodeDuZhuji) || ctx.Stacks(target, poisonOf(ctx)) == 0 || node.Status == "" {
		if _, err := ctx.SettleDefault(target); err != nil {
			return fmt.Errorf("baicao: 封脉术 on %d: %w", target, err)
		}
		return nil
	}
	if _, err := ctx.Damage(api.DamageSpec{Target: target, From: api.SettleRef{Skill: c.Skill}}); err != nil {
		return fmt.Errorf("baicao: 封脉术 on poisoned %d: %w", target, err)
	}
	if !ctx.Alive(target) {
		return nil
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: target, Effect: rowSealDu}); err != nil {
		return fmt.Errorf("baicao: 封脉术 raised 禁疗 on %d: %w", target, err)
	}
	return nil
}

// poisonOf is 毒蚀's status (the node row's status_id).
func poisonOf(ctx api.Context) api.StatusID {
	d, _ := ctx.Effect(nodeDuLianqi)
	return d.Status
}

// detonate is 蚀骨引 (bcd_d1, 04 §7.2, §7.3): refused on a target without
// the detonate row's status (毒蚀; nothing spent). The hit settles the
// skill coefficient once per layer, at most the row's flat_value (a
// ModStacks single-hit modifier: the kernel reads the layers), then the
// layers are cleared (consumed).
type detonate struct{ api.BaseSkill }

var _ api.SkillBehavior = detonate{}

// Validate implements api.SkillBehavior.
func (detonate) Validate(ctx api.Context, c api.Cast) error {
	row, ok := ctx.Effect(rowDetonate)
	if !ok {
		return fmt.Errorf("baicao: unknown effect %s", rowDetonate)
	}
	if ctx.Stacks(c.Target, row.Status) == 0 {
		return api.Reject(api.RejectConditionUnmet, "蚀骨引 needs 毒蚀 on the target")
	}
	return nil
}

// OnHit implements api.SkillBehavior.
func (detonate) OnHit(ctx api.Context, _ api.Cast, target api.EntityID) error {
	row, ok := ctx.Effect(rowDetonate)
	if !ok {
		return fmt.Errorf("baicao: unknown effect %s", rowDetonate)
	}
	if ctx.Stacks(target, row.Status) == 0 {
		return nil // the layers ran out during the windup: nothing to settle
	}
	if _, err := ctx.SettleDefault(target, api.HitMod{Effect: rowDetonate, Use: api.ModStacks}); err != nil {
		return fmt.Errorf("baicao: 蚀骨引 on %d: %w", target, err)
	}
	if !ctx.Alive(target) {
		return nil
	}
	if _, err := ctx.RemoveStatus(target, row.Status); err != nil {
		return fmt.Errorf("baicao: 蚀骨引 clears %s on %d: %w", row.Status, target, err)
	}
	return nil
}

// furnace is 百毒归炉 (bcd_d2, 04 §7.2): on each enemy the kernel selects
// within its radius, the remaining ticks of every 毒蚀 instance settle now
// at the settle row's share and those layers go (Context.SettleDot). The
// skill row itself deals nothing; an enemy without 毒蚀 takes nothing.
type furnace struct{ api.BaseSkill }

var _ api.SkillBehavior = furnace{}

// OnHit implements api.SkillBehavior.
func (furnace) OnHit(ctx api.Context, _ api.Cast, target api.EntityID) error {
	if _, err := ctx.SettleDot(api.DotSettleSpec{Target: target, Dot: nodeDuLianqi, Ratio: rowSettle}); err != nil {
		return fmt.Errorf("baicao: 百毒归炉 on %d: %w", target, err)
	}
	return nil
}

// fog is 腐灵毒雾 (bcd_a1, 04 §7.2): the damage area (ticks from one
// interval after the commit) and the in_poison_field mark area are the
// kernel's commit effects; the skill row settles nothing at the commit
// (its coefficient is the area's, folded by the timeline, not a hit).
type fog struct{ api.BaseSkill }

var _ api.SkillBehavior = fog{}

// OnHit implements api.SkillBehavior.
func (fog) OnHit(api.Context, api.Cast, api.EntityID) error { return nil }
