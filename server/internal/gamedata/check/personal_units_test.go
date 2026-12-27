package check

import "testing"

// P2-A20: quest/personal_units (CFG-X-PERSONAL-UNIT). The unit's monster
// template carries the quest_personal tag and no spawn pool draws a
// quest_personal template (personal units never enter the spawn pools or
// their budgets, 03_content/08 §2 SQ105); a unit is dropped beyond its
// leave radius, which is not inside its trigger circle; a KILL unit counts
// its own template. The trigger marker is resolved by CFG-X-MAP-REFS
// (x-map-ref markers/EVENT).

func personalFixture(t *testing.T) *fixture {
	f := newFixture(t).use("quest/personal_units", "monster/monster_templates", "world/spawn_groups")
	tpl := deep(f.row("monster/monster_templates", 0)).(map[string]any)
	id := f.row("quest/personal_units", 0)["monster_id"]
	tpl["id"], tpl["monster_id"], tpl["tags"] = id, id, []any{"quest_personal"}
	f.setRows("monster/monster_templates", append(f.rows("monster/monster_templates"), tpl))
	return f
}

func TestPersonalUnitExamplePasses(t *testing.T) {
	mustPass(t, personalFixture(t).run(ExtraPersonalUnit))
}

func TestPersonalUnitNeedsTaggedTemplate(t *testing.T) {
	f := personalFixture(t)
	rows := f.rows("monster/monster_templates")
	rows[len(rows)-1]["tags"] = []any{}
	mustFail(t, f.run(ExtraPersonalUnit), ExtraPersonalUnit, "monster_id", "quest_personal")

	f = personalFixture(t)
	f.row("quest/personal_units", 0)["monster_id"] = "no_such_monster"
	f.row("quest/personal_units", 0)["objective_ref"] = "no_such_monster"
	mustFail(t, f.run(ExtraPersonalUnit), ExtraPersonalUnit, "monster_id", "no_such_monster")
}

func TestPersonalTemplateNotInSpawnPools(t *testing.T) {
	f := personalFixture(t)
	f.row("world/spawn_groups", 0)["monster_pool"] = []any{f.row("quest/personal_units", 0)["monster_id"]}
	mustFail(t, f.run(ExtraPersonalUnit), ExtraPersonalUnit, "monster_pool", "quest_personal")
}

func TestPersonalUnitLeaveRadiusAndKillRef(t *testing.T) {
	f := personalFixture(t)
	f.row("quest/personal_units", 0)["leave_radius_m"] = 1.0
	mustFail(t, f.run(ExtraPersonalUnit), ExtraPersonalUnit, "leave_radius_m")

	f = personalFixture(t)
	f.row("quest/personal_units", 0)["objective_ref"] = "someone_else"
	mustFail(t, f.run(ExtraPersonalUnit), ExtraPersonalUnit, "objective_ref", "someone_else")
}
