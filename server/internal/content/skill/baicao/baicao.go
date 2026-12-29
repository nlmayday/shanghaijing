// Package baicao is the alchemist's (百草丹谷, 丹修) content (P2-F03;
// 02_requirements/04 §7.2, §7.3): the behaviours of the skills whose rows
// carry a mechanism and the 炼气 and 筑基 manual node passives, registered
// by the keys data/config names (skills.behavior_id, effects.handler_id).
//
// The skills without a mechanism of their own run on the kernel's generic
// behaviour (combat-and-items.md §7): 丹火 bcd_a0, 腐灵毒雾 bcd_a1 (its
// damage area and the in_poison_field mark area), 生息阵 bcd_h1 (heal
// area, per-tick target cap) and 还阳印 bcd_h2 (shield and heal-received
// buff on the resolved friendly target). Every number comes from the rows
// through api.Context; modules name rows, never values.
package baicao

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// Configuration row IDs the modules name (references, not numbers).
const (
	// skillBasic is 丹火, the first skill of 毒经炼气 (SKILL-MANUALS-V1
	// node.bcd_du_lianqi.skill_ids; the tests hold it equal).
	skillBasic api.SkillID = "bcd_a0"

	rowCleanse  api.EffectID = "bcd_a2_cleanse"         // 回春术's normal cleanse
	rowDetonate api.EffectID = "bcd_d1_detonate"        // 蚀骨引: 毒蚀 status, layer cap
	rowSettle   api.EffectID = "bcd_d2_settle"          // 百毒归炉: settle share
	rowSealDu   api.EffectID = "bcd_du_zhuji_anti_heal" // 封脉术's 禁疗 raised by 毒经筑基

	nodeDuLianqi api.EffectID = "bcd_du_lianqi" // 毒蚀: the node row is the damage over time
	nodeDuZhuji  api.EffectID = "bcd_du_zhuji"

	handlerDetonate api.HandlerID = "consume_layers_per_layer"
	handlerSettle   api.HandlerID = "settle_remaining_dot"
)

// healTimingNodes are the 回春经 nodes that act on a heal's result (炼气:
// 生息 after an effective heal; 筑基: a shield when healing a target below
// 30% HP, once per window). The kernel calls no hook at a heal (hit
// hooks only), so they cannot be expressed with the P2-F03 contract
// change; reported to the controller. Mounting one fails loudly.
var healTimingNodes = []api.HandlerID{"bcd_hui_lianqi", "bcd_hui_zhuji"}

// laterNodes are node passives past 筑基: their realms open after P2 and are
// not part of P2-F03. Registered so the configuration check passes; a
// mounted one fails loudly.
var laterNodes = []api.HandlerID{
	"bcd_du_jindan", "bcd_du_yuanying", "bcd_du_huashen",
	"bcd_hui_jindan", "bcd_hui_yuanying", "bcd_hui_huashen",
}

// Register adds the alchemist's modules to r. Registering twice in one
// registry fails (duplicate keys).
func Register(r *api.Registry) error {
	skills := map[api.BehaviorID]api.SkillBehavior{
		"bcd_a1": fog{}, "bcd_a2": rejuvenation{}, "bcd_a3": seal{}, "bcd_d1": detonate{}, "bcd_d2": furnace{},
	}
	for _, k := range slices.Sorted(maps.Keys(skills)) {
		if err := r.RegisterSkill(k, skills[k]); err != nil {
			return fmt.Errorf("baicao: %w", err)
		}
	}
	effects := map[api.HandlerID]api.EffectHandler{
		handlerDetonate:             rowOnly{},
		handlerSettle:               rowOnly{},
		api.HandlerID(nodeDuLianqi): duLianqi{},
		api.HandlerID(nodeDuZhuji):  mounted{},
	}
	for _, k := range healTimingNodes {
		effects[k] = unopened{key: k, why: "needs a heal timing the kernel does not call"}
	}
	for _, k := range laterNodes {
		effects[k] = unopened{key: k, why: "is not implemented before its realm opens"}
	}
	for _, k := range slices.Sorted(maps.Keys(effects)) {
		if err := r.RegisterEffect(k, effects[k]); err != nil {
			return fmt.Errorf("baicao: %w", err)
		}
	}
	return nil
}

// rowOnly is a skill-level mechanism row the skill behaviour reads
// (bcd_d1_detonate, bcd_d2_settle); the generic behaviour does not apply
// it (api.ReadOnlyRow).
type rowOnly struct{ api.BaseEffect }

var _ api.ReadOnlyRow = rowOnly{}

// ReadOnlyRow implements api.ReadOnlyRow.
func (rowOnly) ReadOnlyRow() bool { return true }

// mounted is a node passive whose mechanism lives in a skill behaviour
// (毒经筑基 in 封脉术): the kernel mounts it so the behaviour can see it
// (Context.HasEffect); the instance itself does nothing.
type mounted struct{ api.BaseEffect }

// unopened is a node passive P2-F03 does not implement; mounting it fails
// loudly instead of silently doing nothing.
type unopened struct {
	api.BaseEffect
	key api.HandlerID
	why string
}

// OnApply implements api.EffectHandler.
func (u unopened) OnApply(api.Context, api.EffectInstance) error {
	return fmt.Errorf("baicao: node passive %s %s", u.key, u.why)
}
