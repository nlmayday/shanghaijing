// Package loadout is a character's manual and skill bar (P2-A09;
// 02_requirements/04 §2.2, §2.4; 06 §11; FR-ART-001, FR-ART-002): the
// SKILL_LOADOUT_SET and MANUAL_SWITCH asset commands and the read the
// world restores both from on entering.
//
// One MANUAL_SWITCH is one asset transaction under the character lock: the
// fee (rules/realm.ManualSwitchCost: the configured minutes of standard
// grinding stone of the current realm; the first trial and the first switch
// after each major breakthrough free), the wallet debit (SINK /
// MANUAL_SWITCH), the new manual, the bar fitted to it (rules/skill.FitBar),
// the absolute end of the cooldown and the free-switch record commit
// together or not at all; a retry with the same request_id is the stored
// result (the executor's idempotency). SKILL_LOADOUT_SET checks the bar
// against the character's node and manual (rules/skill.ValidateSlots) and
// stores it. Neither touches a cooldown: cooldowns live in the world's
// state and nothing here reads or writes them.
//
// The world refuses both before they get here while the character is in
// combat, channelling or outside a safe zone (world/scene loadout.go); the
// kernel decides everything the database holds: node, manual, bar, fee,
// cooldown and balance.
package loadout

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// Configuration read by the domain.
const (
	classesTable = "class/classes"
	// FeeCurrency is the currency of the switch fee: spirit stone (06 §11
	// 消耗相当于……的灵石; eco/currencies row id).
	FeeCurrency = "spirit_stone"
)

// Rules are the bar rules and the switch rule with each class's manuals
// (class/classes.manual_ids; the first is a new character's manual).
type Rules struct {
	Skill   skill.Params
	Realm   rrealm.Params
	manuals map[build.ClassID][]build.ManualID
}

// BindRules reads class/classes next to the bound skill and realm
// parameters.
func BindRules(src bind.Source, sp skill.Params, rp rrealm.Params) (Rules, error) {
	if err := sp.Validate(); err != nil {
		return Rules{}, fmt.Errorf("loadout: %w", err)
	}
	if err := rp.Validate(); err != nil {
		return Rules{}, fmt.Errorf("loadout: %w", err)
	}
	r := Rules{Skill: sp, Realm: rp, manuals: map[build.ClassID][]build.ManualID{}}
	for _, row := range src.ActiveRows(classesTable) {
		id, _ := row["class_id"].(string)
		list, _ := row["manual_ids"].([]any)
		for _, m := range list {
			if s, ok := m.(string); ok && s != "" {
				r.manuals[build.ClassID(id)] = append(r.manuals[build.ClassID(id)], build.ManualID(s))
			}
		}
	}
	if len(r.manuals) == 0 {
		return Rules{}, fmt.Errorf("loadout: %s lists no manuals", classesTable)
	}
	return r, nil
}

// DefaultManual is the manual of a character of class with no row.
func (r Rules) DefaultManual(class build.ClassID) (build.ManualID, bool) {
	ms := r.manuals[class]
	if len(ms) == 0 {
		return "", false
	}
	return ms[0], true
}

// OfClass reports whether m is a manual of class.
func (r Rules) OfClass(class build.ClassID, m build.ManualID) bool {
	for _, x := range r.manuals[class] {
		if x == m {
			return true
		}
	}
	return false
}
