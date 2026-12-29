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
