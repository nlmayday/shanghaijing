package baicao

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// ownNode reports the mounted node passive itself: the kernel mounts the
// node row as a permanent instance without status on the alchemist (its
// source is its holder).
func ownNode(e api.EffectInstance) bool { return e.Source == e.Holder && e.Status == "" }

// duLianqi is 毒经炼气 (bcd_du_lianqi, 04 §7.3): a 丹火 hit on a target
// standing in 腐灵毒雾 (the row's trigger condition TARGET_IN_POISON_FIELD,
// checked by the kernel) applies the node row to that target: 毒蚀, a
// damage over time stacking by its status (up to max_stacks, each layer
// refreshing the duration without adding ticks; 05 §7.0.1, §8). Hits of
// other skills are not fires (api.ErrNotFired).
type duLianqi struct{ api.BaseEffect }

var _ api.EffectHandler = duLianqi{}

// OnHit implements api.EffectHandler.
func (duLianqi) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	if !ownNode(e) || ev.Ref.Skill != skillBasic || !ctx.Alive(ev.Target) {
		return api.ErrNotFired
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: e.Effect}); err != nil {
		return fmt.Errorf("baicao: %s on %d: %w", e.Effect, ev.Target, err)
	}
	return nil
}

// huiLianqi is 回春经炼气 (bcd_hui_lianqi, 04 §7.3): after 回春术 restores
// HP (an effective heal; a heal the missing HP or the budget clipped to
// nothing is not one), the alchemist gets the node row: 1 layer of 生息
// for its duration (status and duration from the row). It acts at the
// post-heal timing (P2-F03b 合同变更); other heals are not fires.
type huiLianqi struct{ api.BaseEffect }

var _ api.HealWatcher = huiLianqi{}

// OnHealed implements api.HealWatcher.
func (huiLianqi) OnHealed(ctx api.Context, e api.EffectInstance, ev api.HealEvent) error {
	if !ownNode(e) || ev.Skill != skillRejuvenation || ev.Effective <= 0 {
		return api.ErrNotFired
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: ctx.Self(), Effect: e.Effect}); err != nil {
		return fmt.Errorf("baicao: %s on %d: %w", e.Effect, ctx.Self(), err)
	}
	return nil
}

// huiZhuji is 回春经筑基 (bcd_hui_zhuji, 04 §7.3): healing a target below
// a share of its max HP adds the node row's shield (max_hp_ratio_bps of
// the target's max HP) on that target, once per window. The threshold
// (trigger condition TARGET_HP_BELOW_<percent>, judged on the HP before
// the heal) and the window (trigger icd_ms) are the row's trigger, which
// the kernel applies before the post-heal timing (P2-F03b 合同变更).
type huiZhuji struct{ api.BaseEffect }

var _ api.HealWatcher = huiZhuji{}

// OnHealed implements api.HealWatcher.
func (huiZhuji) OnHealed(ctx api.Context, e api.EffectInstance, ev api.HealEvent) error {
	if !ownNode(e) || !ctx.Alive(ev.Target) {
		return api.ErrNotFired
	}
	if _, err := ctx.Shield(api.ShieldSpec{Target: ev.Target, From: api.SettleRef{Effect: e.Effect}}); err != nil {
		return fmt.Errorf("baicao: %s shield on %d: %w", e.Effect, ev.Target, err)
	}
	return nil
}
