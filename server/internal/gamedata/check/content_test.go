package check

import (
	"fmt"
	"strings"
	"testing"
)

// CFG-CHK-002–005: product counts and the structural rules beside them.

var realmIDs = []string{"lianqi", "zhuji", "jindan", "yuanying", "huashen"}

func classID(i int) string { return fmt.Sprintf("class%d", i) }

// realmsAndNodes: 5 realms, 20 nodes, 4 per realm.
func realmsAndNodes(f *fixture) {
	f.gen("realm/realms", "realm", 5, func(i int, r map[string]any) {
		r["id"], r["realm_id"], r["realm_order"] = realmIDs[i], realmIDs[i], int64(i+1)
	})
	f.gen("realm/realm_nodes", "node_", 20, func(i int, r map[string]any) {
		r["node_id"], r["realm_id"], r["stage_index"] = int64(i+1), realmIDs[i/4], int64(i%4+1)
		delete(r, "trial_id")
	})
}

// classesAndManuals: 4 classes × 8 active skills, 2 manuals each.
func classesAndManuals(f *fixture) {
	f.gen("class/classes", "c", 4, func(i int, r map[string]any) {
		r["id"], r["class_id"] = classID(i), classID(i)
		skills := make([]any, 8)
		for k := range skills {
			skills[k] = fmt.Sprintf("%s-sk%d", classID(i), k)
		}
		r["active_skill_ids"] = skills
		r["basic_attack_skill_id"] = skills[0]
		r["manual_ids"] = []any{fmt.Sprintf("%s-m0", classID(i)), fmt.Sprintf("%s-m1", classID(i))}
	})
	f.gen("skill/manuals", "m", 8, func(i int, r map[string]any) {
		id := fmt.Sprintf("%s-m%d", classID(i/2), i%2)
		r["id"], r["manual_id"], r["class_id"] = id, id, classID(i/2)
	})
}

func countsFixture(t *testing.T) *fixture {
	f := newFixture(t)
	realmsAndNodes(f)
	classesAndManuals(f)
	return f
}

func TestCountsPass(t *testing.T) {
	mustPass(t, countsFixture(t).run("CFG-CHK-002"))
}

func TestCountsOneSkillShort(t *testing.T) {
	f := countsFixture(t)
	r := f.row("class/classes", 3)
	r["active_skill_ids"].([]any)[7] = "class2-sk7" // 31 distinct skills
	mustFail(t, f.run("CFG-CHK-002"), "CFG-CHK-002", "active_skills", "31")
}

func TestCountsExtraNode(t *testing.T) {
	f := countsFixture(t)
	rows := f.rows("realm/realm_nodes")
	extra := deep(rows[19]).(map[string]any)
	extra["id"], extra["node_id"] = "node_extra", int64(21)
	f.setRows("realm/realm_nodes", append(rows, extra))
	mustFail(t, f.run("CFG-CHK-002"), "CFG-CHK-002", "realm_nodes", "21")
}

func TestCountsManualsNotTwoPerClass(t *testing.T) {
	f := countsFixture(t)
	f.row("skill/manuals", 7)["class_id"] = classID(0)
	mustFail(t, f.run("CFG-CHK-002"), "CFG-CHK-002", "class3", "manual")
}

// equipmentFixture: 8 slots whose base EPU adds up to set_base_epu, 55
// templates (5 realms × (7 slots + 4 class weapons)), 7 sets, 8 uniques all
// listed in set/sources for their realm.
func equipmentFixture(t *testing.T) *fixture {
	f := newFixture(t)
	realmsAndNodes(f)
	classesAndManuals(f)
	slots := []string{"weapon", "head", "robe", "wrist", "boots", "neck", "ring", "jade"}
	f.gen("item/slots", "slot", 8, func(i int, r map[string]any) {
		r["id"], r["slot_id"] = slots[i], slots[i]
		r["class_restriction"] = "NONE"
		if i == 0 {
			r["class_restriction"] = "CLASS_WEAPON"
		}
		r["base_epu"] = map[string]any{"attack_epu": int64(1000000), "hp_epu": int64(1000000), "defense_epu": int64(625000)}
	})
	f.row("affix/budgets", 0)["set_base_epu"] = int64(8 * 2625000)
	var n int
	f.gen("item/equipment_templates", "tpl", 55, func(i int, r map[string]any) {
		realm, k := realmIDs[i/11], i%11
		r["realm_band"] = realm
		if k < 4 {
			r["slot_id"], r["allowed_classes"] = "weapon", []any{classID(k)}
		} else {
			r["slot_id"], r["allowed_classes"] = slots[k-3], []any{}
		}
		n++
	})
	f.gen("set/sets", "set", 7, nil)
	f.gen("set/unique_items", "uni", 8, func(i int, r map[string]any) { r["realm_band"] = "huashen" })
	uniques := make([]any, 8)
	for i := range uniques {
		uniques[i] = fmt.Sprintf("uni%d", i)
	}
	f.row("set/sources", 0)["unique_ids"] = uniques
	return f
}

func TestEquipmentPass(t *testing.T) {
	mustPass(t, equipmentFixture(t).run("CFG-CHK-003"))
}

func TestEquipmentTemplateCount(t *testing.T) {
	f := equipmentFixture(t)
	f.setRows("item/equipment_templates", f.rows("item/equipment_templates")[:54])
	mustFail(t, f.run("CFG-CHK-003"), "CFG-CHK-003", "equipment_templates", "54")
}

func TestEquipmentRealmMissingClassWeapon(t *testing.T) {
	f := equipmentFixture(t)
	f.row("item/equipment_templates", 11)["allowed_classes"] = []any{classID(1)} // zhuji loses class0's weapon
	mustFail(t, f.run("CFG-CHK-003"), "CFG-CHK-003", "zhuji", "class0", "weapon")
}

func TestEquipmentBaseBudget(t *testing.T) {
	f := equipmentFixture(t)
	f.row("affix/budgets", 0)["set_base_epu"] = int64(8*2625000 + 1)
	mustFail(t, f.run("CFG-CHK-003"), "CFG-CHK-003", "set_base_epu")
}

func TestEquipmentUnreachableThreshold(t *testing.T) {
	f := equipmentFixture(t)
	f.row("set/sets", 2)["thresholds"].([]any)[2].(map[string]any)["piece_count"] = int64(7)
	mustFail(t, f.run("CFG-CHK-003"), "CFG-CHK-003", "set2", "7")
}

func TestEquipmentUniqueWithoutSource(t *testing.T) {
	f := equipmentFixture(t)
	f.row("set/sources", 0)["unique_ids"] = []any{"uni0", "uni1", "uni2", "uni3", "uni4", "uni5", "uni6"}
	mustFail(t, f.run("CFG-CHK-003"), "CFG-CHK-003", "uni7", "source")
}

func TestEquipmentUniqueSourceWrongRealm(t *testing.T) {
	f := equipmentFixture(t)
	f.row("set/unique_items", 5)["realm_band"] = "jindan"
	mustFail(t, f.run("CFG-CHK-003"), "CFG-CHK-003", "uni5", "jindan")
}

// soulsFixture: 6 species, each with its own ability skill owned by it.
func soulsFixture(t *testing.T) *fixture {
	f := newFixture(t).use("soul/soul_craft_rules", "soul/soul_quality_rules")
	f.gen("soul/soul_species", "sp", 6, func(i int, r map[string]any) {
		r["active_skill_id"] = fmt.Sprintf("ab%d", i)
	})
	f.gen("skill/skills", "ab", 6, func(i int, r map[string]any) {
		r["class_owner"], r["route"], r["soul_owner"] = nil, nil, fmt.Sprintf("sp%d", i)
	})
	return f
}

func TestSoulsPass(t *testing.T) {
	mustPass(t, soulsFixture(t).run("CFG-CHK-004"))
}

func TestSoulsOneSpeciesShort(t *testing.T) {
	f := soulsFixture(t)
	f.setRows("soul/soul_species", f.rows("soul/soul_species")[:5])
	mustFail(t, f.run("CFG-CHK-004"), "CFG-CHK-004", "soul_species", "5")
}

func TestSoulsAbilityNotOwned(t *testing.T) {
	f := soulsFixture(t)
	f.row("skill/skills", 4)["soul_owner"] = "sp0"
	mustFail(t, f.run("CFG-CHK-004"), "CFG-CHK-004", "sp4")
}

func TestSoulsCraftReachesTop(t *testing.T) {
	f := soulsFixture(t)
	f.row("soul/soul_craft_rules", 0)["to_quality_id"] = "xian"
	mustFail(t, f.run("CFG-CHK-004"), "CFG-CHK-004", "xian", "to_quality_id")
}

func TestSoulsBoundIntoTopPool(t *testing.T) {
	f := soulsFixture(t)
	f.row("soul/soul_quality_rules", 0)["max_quality_by_source_category"].(map[string]any)["GUILD"] = "shen"
	mustFail(t, f.run("CFG-CHK-004"), "CFG-CHK-004", "GUILD", "shen")
}

// monstersFixture: 40 region monsters and 3 team bosses with loot profiles.
func monstersFixture(t *testing.T) *fixture {
	f := newFixture(t).use("loot/loot_profiles")
	f.gen("monster/monster_templates", "mon", 43, func(i int, r map[string]any) {
		r["rank"], r["loot_profile_id"] = "NORMAL", "normal_field"
		if i >= 40 {
			r["rank"], r["loot_profile_id"] = "TEAM_BOSS", "team_boss_instance"
		}
	})
	return f
}

func TestMonstersPass(t *testing.T) {
	mustPass(t, monstersFixture(t).run("CFG-CHK-005"))
}

// devMonster appends a dev_only template (the dev training spot's
// high-damage monster, P1-C14) to the monsters fixture.
func devMonster(f *fixture, scope ...any) map[string]any {
	rows := f.rows("monster/monster_templates")
	r := deep(rows[0]).(map[string]any)
	r["id"], r["monster_id"] = "mdev", "mdev"
	r["tags"], r["environment_scope"] = []any{"dev_only"}, scope
	f.setRows("monster/monster_templates", append(rows, r))
	return r
}

// A dev_only template is not one of the 40 regional monsters and its empty
// loot never blocks publication; it must apply to dev and test only, so a
// formal environment cannot load it.
func TestMonstersDevOnlyTemplate(t *testing.T) {
	f := monstersFixture(t)
	devMonster(f, "dev", "test")
	mustPass(t, f.run("CFG-CHK-005"))

	f = monstersFixture(t)
	devMonster(f, "dev", "test", "production")
	mustFail(t, f.run("CFG-CHK-005"), "CFG-CHK-005", "mdev", "dev_only", "environment_scope")

	f = monstersFixture(t)
	devMonster(f)
	mustFail(t, f.run("CFG-CHK-005"), "CFG-CHK-005", "mdev", "environment_scope")

	f = monstersFixture(t)
	r := devMonster(f, "dev", "test")
	r["loot_profile_id"] = EmptyLootProfileID
	f.rows("loot/loot_profiles")[0]["id"] = EmptyLootProfileID
	ctx := f.context()
	ctx.Release = true
	for _, fd := range checkMonsters(ctx) {
		if strings.Contains(fd.String(), "mdev") && fd.Blocking {
			t.Errorf("a dev_only template's empty loot blocks publication: %s", fd)
		}
	}
}

// ISS-330: a tutorial_only template (the tutorial fox m101_tut) is not one
// of the 40 regional monsters either, but loads everywhere and still needs
// its loot profile.
func TestMonstersTutorialOnlyTemplate(t *testing.T) {
	f := monstersFixture(t)
	rows := f.rows("monster/monster_templates")
	r := deep(rows[0]).(map[string]any)
	r["id"], r["monster_id"], r["tags"] = "mtut", "mtut", []any{"tutorial_only"}
	f.setRows("monster/monster_templates", append(rows, r))
	mustPass(t, f.run("CFG-CHK-005"))
	r["loot_profile_id"] = "nope"
	mustFail(t, f.run("CFG-CHK-005"), "CFG-CHK-005", "mtut", "nope")
}

// P2-A20: a quest_personal template (a personal quest unit, SQ105 and
// SQ106) is a quest variant, not one of the 40 regional monsters; its loot
// profile must still exist.
func TestMonstersQuestPersonalTemplate(t *testing.T) {
	f := monstersFixture(t)
	rows := f.rows("monster/monster_templates")
	r := deep(rows[0]).(map[string]any)
	r["id"], r["monster_id"], r["tags"] = "mpers", "mpers", []any{"quest_personal"}
	f.setRows("monster/monster_templates", append(rows, r))
	mustPass(t, f.run("CFG-CHK-005"))
	r["loot_profile_id"] = "nope"
	mustFail(t, f.run("CFG-CHK-005"), "CFG-CHK-005", "mpers", "nope")
}

func TestMonstersRegionCount(t *testing.T) {
	f := monstersFixture(t)
	f.row("monster/monster_templates", 0)["status"] = "deprecated"
	mustFail(t, f.run("CFG-CHK-005"), "CFG-CHK-005", "region_monsters", "39")
}

func TestMonstersTeamBossCount(t *testing.T) {
	f := monstersFixture(t)
	f.row("monster/monster_templates", 42)["rank"] = "ELITE"
	mustFail(t, f.run("CFG-CHK-005"), "CFG-CHK-005", "team_bosses", "2")
}

func TestMonstersLootProfileMissing(t *testing.T) {
	f := monstersFixture(t)
	f.row("monster/monster_templates", 3)["loot_profile_id"] = "nope"
	mustFail(t, f.run("CFG-CHK-005"), "CFG-CHK-005", "mon3", "nope")
}

// DEC-2026-135②: a monster on the empty P1 loot placeholder warns in
// development and blocks at publication.
func TestMonstersEmptyLootPlaceholder(t *testing.T) {
	f := monstersFixture(t)
	f.row("monster/monster_templates", 3)["loot_profile_id"] = EmptyLootProfileID
	f.rows("loot/loot_profiles")[0]["id"] = EmptyLootProfileID
	ctx := f.context()
	fs := checkMonsters(ctx)
	mustFail(t, fs, "CFG-CHK-005", "mon3", "loot_profile_p1_none", "P2")
	for _, fd := range fs {
		if strings.Contains(fd.String(), EmptyLootProfileID) && fd.Blocking {
			t.Errorf("development finding blocks: %s", fd)
		}
	}
	ctx.Release = true
	blocked := false
	for _, fd := range checkMonsters(ctx) {
		if strings.Contains(fd.String(), EmptyLootProfileID) && fd.Blocking {
			blocked = true
		}
	}
	if !blocked {
		t.Error("release mode does not block the placeholder")
	}
}
