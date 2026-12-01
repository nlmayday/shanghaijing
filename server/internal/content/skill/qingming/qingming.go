// Package qingming is the swordsman's (青冥剑宗) content (P1-F02;
// 02_requirements/04 §5.2, §5.3): the behaviours of the skills whose rows
// carry a mechanism and the manual node passives, registered by the keys
// data/config names (skills.behavior_id, effects.handler_id).
//
// The skills without a mechanism of their own run on the kernel's generic
// behaviour (combat-and-items.md §7): 普攻 qmj_a0, 斩风 qmj_a1 and 御剑突进
// qmj_a2 (its dash, shield and super armour are the kernel's: movement_rule
// DASH, DEC-2026-141②). Every number comes from the rows through
// api.Context; modules name rows (SettleRef, HitMod), never values.
package qingming

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// Skill-level mechanism handlers (effects.handler_id of skill rows): the
// skill behaviour reads these rows; the timeline binding gives them the
// same meaning (gamedata/bind skillHandlers).
const (
	handlerSingleTarget  api.HandlerID = "single_target_factor"
	handlerConsumeBonus  api.HandlerID = "consume_target_status_bonus"
	handlerRequireStatus api.HandlerID = "require_target_status"
	handlerWithoutFactor api.HandlerID = "without_status_factor"
	handlerShaLianqi     api.HandlerID = "qmj_sha_lianqi"
	handlerQingLianqi    api.HandlerID = "qmj_qing_lianqi"
	castTypeBasic                      = "BASIC_ATTACK"
	// maxMods is the modifier buffer of one hit (not a gameplay number).
	maxMods = 4
)

// Behaviour keys (skills.behavior_id).
var skillKeys = []api.BehaviorID{"qmj_a3", "qmj_s1", "qmj_s2", "qmj_q1"}

// fieldKeys are ground-field skills: the zone is the kernel's (commit
// effects), the skill row itself settles nothing (coefficient 0).
var fieldKeys = []api.BehaviorID{"qmj_q2"}

// Node passives past 炼气 (manuals.passive_nodes): their realms open after
// P1 (P2 realm task), and their mechanisms need context capabilities the
// kernel does not offer yet (cooldown reduction, passive-gated skill
// modifiers). They are registered so the configuration check passes; a
// mounted one fails loudly.
var laterNodes = []api.HandlerID{
	"qmj_sha_zhuji", "qmj_sha_jindan", "qmj_sha_yuanying", "qmj_sha_huashen",
	"qmj_qing_zhuji", "qmj_qing_jindan", "qmj_qing_yuanying", "qmj_qing_huashen",
}

// Register adds the swordsman's modules to r. Registering twice in one
// registry fails (duplicate keys).
func Register(r *api.Registry) error {
	for _, k := range skillKeys {
		if err := r.RegisterSkill(k, mechanism{}); err != nil {
			return fmt.Errorf("qingming: %w", err)
		}
	}
	for _, k := range fieldKeys {
		if err := r.RegisterSkill(k, field{}); err != nil {
			return fmt.Errorf("qingming: %w", err)
		}
	}
	effects := map[api.HandlerID]api.EffectHandler{
		handlerSingleTarget: rowOnly{}, handlerConsumeBonus: rowOnly{}, handlerRequireStatus: rowOnly{}, handlerWithoutFactor: rowOnly{},
		handlerShaLianqi: shaLianqi{}, handlerQingLianqi: qingLianqi{},
	}
	for _, k := range laterNodes {
		effects[k] = unopened{key: k}
	}
	for _, k := range sortedKeys(effects) {
		if err := r.RegisterEffect(k, effects[k]); err != nil {
			return fmt.Errorf("qingming: %w", err)
		}
	}
	return nil
}
