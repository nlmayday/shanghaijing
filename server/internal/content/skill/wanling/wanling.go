// Package wanling is the beast tamer's (万灵御宗, 御兽) content (P2-F04;
// 02_requirements/04 §8.2, §8.3): the behaviours of the skills whose rows
// carry a mechanism and the 炼气 and 筑基 manual node passives, registered
// by the keys data/config names (skills.behavior_id, effects.handler_id).
//
// The skills without a mechanism of their own run on the kernel's generic
// behaviour (combat-and-items.md §7): 灵弹 wly_a0, 缚灵术 wly_a2 (ground
// root: the control pipeline's ROOT group), 兽印追猎 wly_q1 (its mark is a
// status row), 风缚场 wly_f1 (damage area and slow aura) and 乘风返影
// wly_f2 (the kernel's recast window, handler return_point). Every number
// comes from the rows through api.Context; modules name rows, never values.
package wanling

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// Configuration row IDs the modules name (references, not numbers).
const (
	// skillPounce is 灵兽扑袭, the skill 契兽诀筑基 acts on; skillRoot and
	// skillDash are 缚灵术 and 御风步, the hit skill and the reduced skill of
	// 御风诀筑基 (SKILL-MANUALS-V1 node.<effect>.skill_ids; the tests
	// hold them equal to the parameters).
	skillPounce api.SkillID = "wly_a1"
	skillRoot   api.SkillID = "wly_a2"
	skillDash   api.SkillID = "wly_a3"

	nodeQiLianqi   api.EffectID = "wly_qi_lianqi"
	nodeQiZhuji    api.EffectID = "wly_qi_zhuji"
	nodeFengLianqi api.EffectID = "wly_feng_lianqi"
	nodeFengZhuji  api.EffectID = "wly_feng_zhuji"
	rowStrikes     api.EffectID = "wly_q2_strikes"

	handlerStrikes api.HandlerID = "repeat_strikes_on_status"

	// tagRooted is the ROOT status category (05 §7.0.1): Context.HasTag
	// matches a category as well as a status ID.
	tagRooted api.Tag = "ROOT"
	castBasic         = "BASIC_ATTACK"
)

// Node passives past 筑基: their realms open after P2 and are not part of
// P2-F04. They are registered so the configuration check passes; a mounted
// one fails loudly.
var laterNodes = []api.HandlerID{
	"wly_qi_jindan", "wly_qi_yuanying", "wly_qi_huashen",
	"wly_feng_jindan", "wly_feng_yuanying", "wly_feng_huashen",
}

// Register adds the beast tamer's modules to r. Registering twice in one
// registry fails (duplicate keys).
func Register(r *api.Registry) error {
	skills := map[api.BehaviorID]api.SkillBehavior{
		api.BehaviorID(skillPounce): pounce{}, api.BehaviorID(skillDash): windStep{}, "wly_q2": strikes{}, "wly_f1": field{},
	}
	for _, k := range slices.Sorted(maps.Keys(skills)) {
		if err := r.RegisterSkill(k, skills[k]); err != nil {
			return fmt.Errorf("wanling: %w", err)
		}
	}
	effects := map[api.HandlerID]api.EffectHandler{
		handlerStrikes:                rowOnly{},
		api.HandlerID(nodeQiLianqi):   qiLianqi{},
		api.HandlerID(nodeQiZhuji):    mounted{},
		api.HandlerID(nodeFengLianqi): fengLianqi{},
		api.HandlerID(nodeFengZhuji):  fengZhuji{},
	}
	for _, k := range laterNodes {
		effects[k] = unopened{key: k}
	}
	for _, k := range slices.Sorted(maps.Keys(effects)) {
		if err := r.RegisterEffect(k, effects[k]); err != nil {
			return fmt.Errorf("wanling: %w", err)
		}
	}
	return nil
}

// rowOnly is a skill-level mechanism row the skill behaviour reads
// (wly_q2_strikes: the strike count); the generic behaviour does not apply
// it (api.ReadOnlyRow).
type rowOnly struct{ api.BaseEffect }

var _ api.ReadOnlyRow = rowOnly{}

// ReadOnlyRow implements api.ReadOnlyRow.
func (rowOnly) ReadOnlyRow() bool { return true }

// mounted is a node passive whose mechanism lives in a skill behaviour
// (契兽诀筑基 in 灵兽扑袭): the kernel mounts it so the behaviour can see it
// (Context.HasEffect); the instance itself does nothing.
type mounted struct{ api.BaseEffect }

// unopened is a node passive of a realm P2-F04 does not cover; mounting it
// fails loudly instead of silently doing nothing.
type unopened struct {
	api.BaseEffect
	key api.HandlerID
}

// OnApply implements api.EffectHandler.
func (u unopened) OnApply(api.Context, api.EffectInstance) error {
	return fmt.Errorf("wanling: node passive %s is not implemented before its realm opens", u.key)
}
