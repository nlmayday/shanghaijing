package world

import "github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"

// sceneRulesTable is where a scene type's equip_change_in_combat comes
// from (P2-B07, DEC-2026-054).
const sceneRulesTable = "pk/scene_rules"

// equipInCombatFrom reads equip_change_in_combat by scene type; a scene
// type without the column, or not a boolean, refuses (false).
func equipInCombatFrom(src bind.Source) map[string]bool {
	out := map[string]bool{}
	for _, row := range src.ActiveRows(sceneRulesTable) {
		st, _ := row["scene_type"].(string)
		ok, _ := row["equip_change_in_combat"].(bool)
		if st != "" {
			out[st] = ok
		}
	}
	return out
}
