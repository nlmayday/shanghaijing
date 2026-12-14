package world

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// skillsTable gives each unlock its class (skills.class_owner).
const skillsTable = "skill/skills"

// bindUnlocks splits realm_nodes.unlock_ids by class (P2-B09): every
// unlock ID is a skill_id today (the realm_nodes header: the other unlock
// kinds have no config objects yet), and RealmNodeChanged.unlock_ids and
// CultivationState.next_unlock_ids carry only the player's class. An ID
// without a class owner (none today) is not shown to anyone.
func bindUnlocks(src bind.Source) map[build.ClassID]map[build.Node][]string {
	owner := map[string]build.ClassID{}
	for _, row := range src.ActiveRows(skillsTable) {
		id, _ := row["skill_id"].(string)
		class, _ := row["class_owner"].(string)
		if id != "" && class != "" {
			owner[id] = build.ClassID(class)
		}
	}
	out := map[build.ClassID]map[build.Node][]string{}
	for _, row := range src.ActiveRows(realmNodesTable) {
		n, ok := intOf(row["node_id"])
		list, isList := row["unlock_ids"].([]any)
		if !ok || !isList {
			continue
		}
		for _, u := range list {
			id, _ := u.(string)
			class, known := owner[id]
			if !known {
				continue
			}
			if out[class] == nil {
				out[class] = map[build.Node][]string{}
			}
			out[class][build.Node(n)] = append(out[class][build.Node(n)], id)
		}
	}
	return out
}
