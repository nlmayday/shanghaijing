package bind

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// bindContracts reads skill/skills into skill contracts (06_data/04 §5.3).
func bindContracts(c *bctx) ([]skill.Contract, error) {
	basic := map[string]bool{}
	for _, cl := range c.src.ActiveRows("class/classes") {
		basic[asString(cl["basic_attack_skill_id"])] = true
	}
	var out []skill.Contract
	for _, row := range c.src.ActiveRows("skill/skills") {
		k, err := contractOf(row, basic)
		if err != nil {
			return nil, fmt.Errorf("skill/skills %s: %w", asString(row["id"]), err)
		}
		out = append(out, k)
	}
	c.gap("skill/skills 没有冷却组、技能最小冷却、施法稳定度与预算项（治疗护盾占比、自盾、控制时长）字段：预算检查只覆盖系数与冷却")
	for _, row := range c.src.ActiveRows("skill/skills") {
		if m := asString(row["movement_rule"]); m != "" && !kernelMovements[m] {
			c.gap("skill/skills %s 的 movement_rule %s 内核没有对应位移，不绑定", asString(row["id"]), m)
		}
	}
	return out, nil
}

// kernelMovements are the movement rules the timeline kernel displaces with
// (P1-A21); other rules (RETURN_POINT, DASH_TO_POINT) bind as none.
var kernelMovements = map[string]bool{skill.MovementDash: true, skill.MovementDashToTarget: true}

func contractOf(row map[string]any, basic map[string]bool) (skill.Contract, error) {
	id := asString(row["id"])
	k := skill.Contract{
		SkillID: build.SkillID(id), UnlockNode: build.Node(intOf(row, "unlock_node")), IsFinisher: row["is_finisher"] == true,
		CastType: asString(row["cast_type"]), TargetRule: asString(row["target_rule"]),
		Windup: num.Millis(intOf(row, "windup_ms")), CommitAt: num.Millis(intOf(row, "commit_at_ms")),
		Recovery: num.Millis(intOf(row, "recovery_ms")), Cooldown: num.Millis(intOf(row, "cooldown_ms")),
		ResourceID: asString(row["resource_id"]), Cost: intOf(row, "cost"), RefundRule: asString(row["refund_rule"]),
		ChargeCount: int(intOf(row, "charge_count")), BudgetCoefficient: num.RatioFP(intOf(row, "budget_coefficient_fp")),
		Shape: asString(row["shape"]), AngleDeg: int(intOf(row, "angle")), MaxTargets: int(intOf(row, "max_targets")),
		Collision: asString(row["collision"]), LineOfSight: row["line_of_sight"] == true,
		Coefficient: num.RatioFP(intOf(row, "coefficient_fp")), FlatValue: intOf(row, "flat_value"),
		DamageType: asString(row["damage_type"]), FormulaVersion: asString(row["formula_version"]), HitTiming: asString(row["hit_timing"]),
		Blockable: row["blockable"] == true, Interruptible: row["interruptible"] == true, InterruptPower: int(intOf(row, "interrupt_power")),
		InterruptByDamagePct: num.BPS(intField(row, "interrupt_by_damage_bps", "interrupt_by_damage_pct")), PVPSelfEffectScaleRef: asString(row["pvp_self_effect_scale_ref"]),
		Duration: num.Millis(intOf(row, "duration_ms")), StackRule: asString(row["stack_rule"]), DRGroup: asString(row["DR_group"]),
		LifestealAuthorized: row["lifesteal_authorized"] == true,
	}
	switch {
	case asString(row["soul_owner"]) != "":
		k.Owner, k.Route = asString(row["soul_owner"]), skill.RouteSoul
	case asString(row["monster_owner"]) != "":
		k.Owner, k.Route = asString(row["monster_owner"]), skill.RouteCore
	default:
		k.Owner = asString(row["class_owner"])
		switch {
		case basic[id]:
			k.Route = skill.RouteBasic
		case asString(row["route"]) == "":
			k.Route = skill.RouteCore
		default:
			k.Route = asString(row["route"])
		}
	}
	for _, e := range asList(row["apply_effect_ids"]) {
		k.ApplyEffectIDs = append(k.ApplyEffectIDs, asString(e))
	}
	for _, e := range asList(row["dispel_tags"]) {
		k.DispelTags = append(k.DispelTags, asString(e))
	}
	for _, t := range asList(row["tags"]) {
		if cls, ok := strings.CutPrefix(asString(t), budgetTagPrefix); ok {
			k.BudgetClass = strings.ToUpper(cls)
		}
	}
	if m := asString(row["movement_rule"]); kernelMovements[m] {
		k.Movement = m
	}
	var err error
	for _, f := range []struct {
		key string
		dst *num.Millimetres
	}{{"range_m", &k.Range}, {"radius", &k.Radius}, {"length", &k.Length}, {"width", &k.Width}, {"displacement_m", &k.Displacement}} {
		if *f.dst, err = metresField(row, f.key); err != nil {
			return k, fmt.Errorf("%s: %w", f.key, err)
		}
	}
	return k, nil
}
