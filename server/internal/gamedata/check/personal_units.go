package check

import (
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// ExtraPersonalUnit (P2-A20): quest/personal_units rows the world can run.
// The unit's monster is a monster template tagged quest_personal; no spawn
// pool draws a quest_personal template (personal units never enter the
// spawn pools or their budgets, 03_content/08 §2 SQ105 不占 M106 刷新);
// leave_radius_m is not inside trigger_radius_m; a KILL unit counts its
// own template. The trigger marker is resolved by CFG-X-MAP-REFS.
const ExtraPersonalUnit = "CFG-X-PERSONAL-UNIT"

const (
	personalUnitsTable = "quest/personal_units"
	questPersonalTag   = "quest_personal"
)

func personalUnitBatch() []Check {
	return []Check{
		{ID: ExtraPersonalUnit, Title: "个人任务单位：模板带 quest_personal、不进刷新池、离开半径不小于触发半径、KILL 计自己的模板",
			Level: LevelBlocking, Domains: []string{"quest", "monster", "world"}, Run: checkPersonalUnits, Extra: true},
	}
}

// isQuestPersonal reports a row tagged quest_personal (a personal quest
// unit's monster template).
func isQuestPersonal(d map[string]any) bool {
	return slices.Contains(strs(list(d, "tags")), questPersonalTag)
}

func checkPersonalUnits(c *Context) []Finding {
	tagged := map[string]bool{}
	known := map[string]bool{}
	for _, r := range c.rows("monster/monster_templates") {
		known[rowID(r)] = true
		tagged[rowID(r)] = isQuestPersonal(r.Data)
	}
	var out []Finding
	for _, r := range c.rows("world/spawn_groups") {
		for _, m := range strs(list(r.Data, "monster_pool")) {
			if tagged[m] {
				out = append(out, fail(ExtraPersonalUnit, r, "/monster_pool",
					"spawn pool %s draws %s template %s: personal units never enter a pool", rowID(r), questPersonalTag, m))
			}
		}
	}
	for _, r := range c.rows(personalUnitsTable) {
		out = append(out, personalUnitRow(r, known, tagged)...)
	}
	return out
}

func personalUnitRow(r gamedata.Row, known, tagged map[string]bool) []Finding {
	var out []Finding
	m := str(r.Data, "monster_id")
	switch {
	case !known[m]:
		out = append(out, fail(ExtraPersonalUnit, r, "/monster_id", "monster_id %s is not a monster template", m))
	case !tagged[m]:
		out = append(out, fail(ExtraPersonalUnit, r, "/monster_id", "monster_id %s is not tagged %s", m, questPersonalTag))
	}
	trigger := metresOf(r.Data, "trigger_radius_m")
	if leave := metresOf(r.Data, "leave_radius_m"); leave < trigger {
		out = append(out, fail(ExtraPersonalUnit, r, "/leave_radius_m", "leave_radius_m %v is inside trigger_radius_m %v",
			leave, trigger))
	}
	if ref := str(r.Data, "objective_ref"); str(r.Data, "objective_event_type") == "KILL" && ref != m {
		out = append(out, fail(ExtraPersonalUnit, r, "/objective_ref", "KILL objective_ref %s is not the unit's monster %s",
			ref, m))
	}
	return out
}

// metresOf reads a metre column for a comparison (YAML gives int64 or a
// decimal literal).
func metresOf(m map[string]any, k string) float64 {
	switch v := m[k].(type) {
	case int64:
		return float64(v)
	case float64:
		return v
	case yamlx.Decimal:
		f, _ := strconv.ParseFloat(string(v), 64)
		return f
	}
	return 0
}
