package wanling

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// The node passives' instances: the kernel mounts the node row as a
// permanent instance without status on the tamer. A handler acts only for
// that mounted instance (its source is its holder); the instances the
// rows put on others (the mark of 契兽诀炼气) or on the tamer (the speed of
// 御风诀炼气, with its status) carry the handler too.
func ownNode(e api.EffectInstance) bool { return e.Source == e.Holder && e.Status == "" }

// qiLianqi is 契兽诀炼气 (wly_qi_lianqi, 04 §8.3): flat_value consecutive
// basic attack hits (灵弹, SKILL-MANUALS-V1 node.wly_qi_lianqi.skill_ids)
// on the same target apply the row's status, 兽印, for its duration. The
// count is the kernel's hit count of the node instance per target; it
// starts over once the mark forms, and ends out of combat or with the
// target's death. The row is a counting trigger source (trigger.counting,
// ISS-380): every qualifying hit counts, only the mark goes through the
// row's interval (Context.CountComplete).
type qiLianqi struct{ api.BaseEffect }

var _ api.EffectHandler = qiLianqi{}

// OnHit implements api.EffectHandler.
func (qiLianqi) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	if !ownNode(e) || ev.Ref.Skill == "" || !ctx.Alive(ev.Target) {
		return nil
	}
	if sk, ok := ctx.Skill(ev.Ref.Skill); !ok || sk.CastType != castBasic {
		return nil
	}
	d, ok := ctx.Effect(e.Effect)
	if !ok {
		return fmt.Errorf("wanling: unknown effect %s", e.Effect)
	}
	n, err := ctx.IncHitCount(e.Effect, ev.Target)
	if err != nil {
		return fmt.Errorf("wanling: %s count: %w", e.Effect, err)
	}
	if int64(n) < d.Flat {
		return nil
	}
	if !ctx.CountComplete(e.Effect, ev.Target) {
		return nil // the payoff is held back by the row's interval; the count is kept (ISS-380)
	}
	if err := ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: e.Effect}); err != nil {
		return fmt.Errorf("wanling: %s apply %s: %w", e.Effect, d.Status, err)
	}
	return nil
}

// fengLianqi is 御风诀炼气 (wly_feng_lianqi, 04 §8.3): mounted so 御风步's
// module can see it; the speed instance 御风步 applies with the same row
// gets its stat from the kernel (a STAT row's own stat_id and flat_value).
type fengLianqi struct{ api.BaseEffect }

// fengZhuji is 御风诀筑基 (wly_feng_zhuji, 04 §8.3): a 缚灵术 hit (the
// node's first skill) takes flat_value ms off 御风步's remaining cooldown
// (its second skill), at most once per the row's trigger ICD. Hits of
// other skills are not fires (api.ErrNotFired: they leave the ICD alone).
type fengZhuji struct{ api.BaseEffect }

var _ api.EffectHandler = fengZhuji{}

// OnHit implements api.EffectHandler.
func (fengZhuji) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	if !ownNode(e) || ev.Ref.Skill != skillRoot {
		return api.ErrNotFired
	}
	d, ok := ctx.Effect(e.Effect)
	if !ok {
		return fmt.Errorf("wanling: unknown effect %s", e.Effect)
	}
	if _, err := ctx.ReduceCooldown(skillDash, num.Millis(d.Flat)); err != nil {
		return fmt.Errorf("wanling: %s: %w", e.Effect, err)
	}
	return nil
}
