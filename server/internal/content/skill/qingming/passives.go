package qingming

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// The node passives' instances: the kernel mounts the node row as a
// permanent instance on the swordsman (no status, Source = Holder; P1-A17
// follow-up ①). The status the row names is what the handler applies with
// the same row (破绽 on the target, 剑气 on the holder); those instances
// carry this handler too. A handler acts only for an instance whose source
// is its holder: the mounted node, or 剑气 on its own swordsman, whom the
// kernel lets through once per hit (one fire per effect, target and root).
func ownNode(e api.EffectInstance) bool { return e.Source == e.Holder }

// shaLianqi is 杀伐炼气 (qmj_sha_lianqi, 04 §5.3): every flat_value effective
// sword hits on the same target (any skill of the swordsman, as the
// timeline binding counts them when the node names no skill) apply the
// row's status, 破绽, for its duration. The count is the kernel's hit count
// of the node instance per target (Context.IncHitCount): it survives a
// formed 破绽, as in the timeline kernel, and ends out of combat or with
// the target's death. The row is a counting trigger source
// (trigger.counting, ISS-380): every hit counts, only 破绽 goes through the
// row's interval (Context.CountComplete).
type shaLianqi struct{ api.BaseEffect }

var _ api.EffectHandler = shaLianqi{}

// OnHit implements api.EffectHandler.
func (shaLianqi) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	if !ownNode(e) || e.Status != "" || ev.Ref.Skill == "" || !ctx.Alive(ev.Target) {
		return nil
	}
	d, ok := ctx.Effect(e.Effect)
	if !ok {
		return fmt.Errorf("qingming: unknown effect %s", e.Effect)
	}
	n, err := ctx.IncHitCount(e.Effect, ev.Target)
	if err != nil {
		return fmt.Errorf("qingming: %s count: %w", e.Effect, err)
	}
	if int64(n) < d.Flat {
		return nil
	}
	if !ctx.CountComplete(e.Effect, ev.Target) {
		return nil // the payoff is held back by the row's interval; the count is kept (ISS-380)
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: e.Effect}); err != nil {
		return fmt.Errorf("qingming: %s apply %s: %w", e.Effect, d.Status, err)
	}
	return nil
}

// qingLianqi is 青元炼气 (qmj_qing_lianqi, 04 §5.3): a basic attack hit (the
// node's skill, SKILL-MANUALS-V1 node.qmj_qing_lianqi.skill_ids) gives the
// holder one layer of the row's status, 剑气, for its duration; the layer
// cap is the status's max_stacks.
type qingLianqi struct{ api.BaseEffect }

var _ api.EffectHandler = qingLianqi{}

// OnHit implements api.EffectHandler.
func (qingLianqi) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	if !ownNode(e) || ev.Ref.Skill == "" {
		return nil
	}
	sk, ok := ctx.Skill(ev.Ref.Skill)
	if !ok || sk.CastType != castTypeBasic {
		return nil
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: e.Holder, Effect: e.Effect}); err != nil {
		return fmt.Errorf("qingming: %s: %w", e.Effect, err)
	}
	return nil
}

// rowOnly is a skill-level mechanism row (single_target_factor, …): the
// skill behaviour reads the row; the generic behaviour does not apply it
// (api.ReadOnlyRow), so no combat.effect.applied names it.
type rowOnly struct{ api.BaseEffect }

var _ api.ReadOnlyRow = rowOnly{}

// ReadOnlyRow implements api.ReadOnlyRow.
func (rowOnly) ReadOnlyRow() bool { return true }

// unopened is a node passive of a realm P1 does not open; mounting it
// fails loudly instead of silently doing nothing.
type unopened struct {
	api.BaseEffect
	key api.HandlerID
}

// OnApply implements api.EffectHandler.
func (u unopened) OnApply(api.Context, api.EffectInstance) error {
	return fmt.Errorf("qingming: node passive %s is not implemented before its realm opens (P2)", u.key)
}

func sortedKeys(m map[api.HandlerID]api.EffectHandler) []api.HandlerID {
	return slices.Sorted(maps.Keys(m))
}
