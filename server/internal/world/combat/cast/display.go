package cast

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// mdegPerDeg converts degrees to the protocol's millidegrees.
const mdegPerDeg = 1000

// aimKinds folds target_rule into SkillAimKind (world_combat.proto).
var aimKinds = map[string]pb.SkillAimKind{
	"ENEMY":        pb.SkillAimKind_SKILL_AIM_KIND_TARGET,
	"ALLY":         pb.SkillAimKind_SKILL_AIM_KIND_TARGET,
	"ALLY_OR_SELF": pb.SkillAimKind_SKILL_AIM_KIND_TARGET,
	"DIRECTION":    pb.SkillAimKind_SKILL_AIM_KIND_DIRECTION,
	"GROUND_POINT": pb.SkillAimKind_SKILL_AIM_KIND_GROUND,
	"SELF":         pb.SkillAimKind_SKILL_AIM_KIND_SELF,
	"SELF_AREA":    pb.SkillAimKind_SKILL_AIM_KIND_SELF,
}

// Target rules of the ally-target skills (ISS-352): ALLY takes a friendly
// other entity, ALLY_OR_SELF a friendly one or the caster (target 0 = the
// caster).
const (
	ruleAlly       = "ALLY"
	ruleAllyOrSelf = "ALLY_OR_SELF"
)

// AimsAlly reports a target rule whose target is an ally (or the caster),
// not an enemy: the skill's effects land on that target, it hits no one.
func AimsAlly(rule string) bool { return rule == ruleAlly || rule == ruleAllyOrSelf }

// displayOf is the SkillDisplay of a skill: names and icon from its row,
// numbers from its contract (the same values the server judges with).
func displayOf(c skill.Contract, row map[string]any) (*pb.SkillDisplay, error) {
	aim, ok := aimKinds[c.TargetRule]
	if !ok {
		return nil, fmt.Errorf("unknown target_rule %q", c.TargetRule)
	}
	rule, ok := pb.SkillTargetRule_value["SKILL_TARGET_RULE_"+c.TargetRule]
	if !ok {
		return nil, fmt.Errorf("unknown target_rule %q", c.TargetRule)
	}
	shape, ok := pb.ShapeKind_value["SHAPE_KIND_"+c.Shape]
	if !ok {
		return nil, fmt.Errorf("unknown shape %q", c.Shape)
	}
	mv := pb.SkillMovement_SKILL_MOVEMENT_NONE
	if m := str(row["movement_rule"]); m != "" {
		v, ok := pb.SkillMovement_value["SKILL_MOVEMENT_"+m]
		if !ok {
			return nil, fmt.Errorf("unknown movement_rule %q", m)
		}
		mv = pb.SkillMovement(v)
	}
	d := &pb.SkillDisplay{
		SkillId: string(c.SkillID), NameKey: str(row["name_key"]), IconId: str(row["icon_id"]),
		AimKind: aim, TargetRule: pb.SkillTargetRule(rule), Movement: mv, RangeMm: uint32(c.Range),
		Shape: pb.ShapeKind(shape), RadiusMm: uint32(c.Radius), LengthMm: uint32(c.Length), WidthMm: uint32(c.Width),
		AngleMdeg: uint32(c.AngleDeg) * mdegPerDeg, ResourceId: c.ResourceID, Cost: c.Cost, CooldownMs: uint32(c.Cooldown),
		// 技能详情 15–18: text keys from the row, damage type and windup
		// from the contract; damage_min/max are the caster's (displayFor).
		DescriptionKey: str(row["desc_key"]), DamageType: c.DamageType, WindupMs: uint32(c.Windup),
		EffectSummaryKey: str(row["effect_summary_key"]),
	}
	if str(row["class_owner"]) != "" && c.Route != skill.RouteBasic {
		// 功法页 21–23 (P2-A09b): class skills only; the basic attack,
		// monster and soul skills keep 0, "" and false.
		d.UnlockNode, d.IsFinisher = uint32(c.UnlockNode), c.IsFinisher
		if c.Route != skill.RouteCore {
			d.ManualId = c.Route
		}
	}
	return d, nil
}
