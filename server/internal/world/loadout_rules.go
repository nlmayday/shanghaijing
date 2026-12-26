package world

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// manualsTable holds the manuals and their switch rule (SKILL-MANUALS-V1).
const manualsTable = "skill/manuals"

// manualSwitchCurrency is the currency of the manual switch fee (06 §11:
// 灵石; domain/loadout charges the same).
const manualSwitchCurrency = "spirit_stone"

// switchPrecondition is where a manual or skill bar change may happen.
type switchPrecondition struct{ safeZone, outOfCombat bool }

// bindSwitchPrecondition reads switch_rule.precondition of every active
// manual: a change needs a safe zone (or being out of combat) when any
// manual asks for it. A manual without the precondition asks for both
// (the strictest reading).
func bindSwitchPrecondition(src bind.Source) switchPrecondition {
	var out switchPrecondition
	for _, row := range src.ActiveRows(manualsTable) {
		rule, _ := row["switch_rule"].(map[string]any)
		pre, ok := rule["precondition"].(map[string]any)
		if !ok {
			return switchPrecondition{safeZone: true, outOfCombat: true}
		}
		safe, _ := pre["safe_zone"].(bool)
		calm, _ := pre["out_of_combat"].(bool)
		out.safeZone, out.outOfCombat = out.safeZone || safe, out.outOfCombat || calm
	}
	return out
}

// loadoutConfig is a scene's manual and skill bar wiring.
func (r *Runtime) loadoutConfig(reload func(port.CharacterID)) *scene.LoadoutConfig {
	return &scene.LoadoutConfig{SafeZone: r.switchPre.safeZone, OutOfCombat: r.switchPre.outOfCombat,
		Realm: r.bundle.Realm.Params, Currency: manualSwitchCurrency, Reload: reload}
}
