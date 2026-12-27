package check

import (
	"fmt"
	"slices"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const (
	chk002 = "CFG-CHK-002"
	chk003 = "CFG-CHK-003"
	chk004 = "CFG-CHK-004"
	chk005 = "CFG-CHK-005"
)

// checkCounts is CFG-CHK-002: classes, manuals (two per class, owned by it),
// distinct active skills, realms and nodes (contiguous 1..n, n per realm).
func checkCounts(c *Context) []Finding {
	var out []Finding
	classes := c.rows("class/classes")
	if c.loaded("class/classes") {
		out = append(out, c.countTarget(chk002, "class/classes", "classes", len(classes))...)
		skills := map[string]bool{}
		for _, r := range classes {
			for _, s := range strs(list(r.Data, "active_skill_ids")) {
				skills[s] = true
			}
		}
		out = append(out, c.countTarget(chk002, "class/classes", "active_skills", len(skills))...)
	}
	if c.loaded("skill/manuals") {
		out = append(out, c.manualsPerClass(classes)...)
	}
	if c.loaded("realm/realms") {
		out = append(out, c.countTarget(chk002, "realm/realms", "realms", len(c.rows("realm/realms")))...)
	}
	if c.loaded("realm/realm_nodes") {
		out = append(out, c.nodes()...)
	}
	return out
}

func (c *Context) manualsPerClass(classes []gamedata.Row) []Finding {
	manuals := c.rows("skill/manuals")
	out := c.countTarget(chk002, "skill/manuals", "manuals", len(manuals))
	per, _ := c.Targets.Count("manuals_per_class")
	owned := map[string][]string{}
	for _, m := range manuals {
		owned[str(m.Data, "class_id")] = append(owned[str(m.Data, "class_id")], rowID(m))
	}
	for _, cl := range classes {
		id := str(cl.Data, "class_id")
		if int64(len(owned[id])) != per {
			out = append(out, fail(chk002, cl, "", "class %s owns %d manuals %v, want %d", id, len(owned[id]), owned[id], per))
		}
		for _, mid := range strs(list(cl.Data, "manual_ids")) {
			if !slices.Contains(owned[id], mid) {
				out = append(out, fail(chk002, cl, "/manual_ids", "manual %s is not a manual of class %s", mid, id))
			}
		}
	}
	return out
}

func (c *Context) nodes() []Finding {
	nodes := c.rows("realm/realm_nodes")
	out := c.countTarget(chk002, "realm/realm_nodes", "realm_nodes", len(nodes))
	var ids []int
	perRealm := map[string]int{}
	for _, n := range nodes {
		v, _ := intv(n.Data, "node_id")
		ids = append(ids, int(v))
		perRealm[str(n.Data, "realm_id")]++
	}
	sort.Ints(ids)
	for i, v := range ids {
		if v != i+1 {
			out = append(out, failTable(chk002, "realm/realm_nodes", "realm_nodes: node_id not contiguous from 1 (found %d at position %d)", v, i+1))
			break
		}
	}
	want, _ := c.Targets.Count("nodes_per_realm")
	for _, realm := range sortedKeys(perRealm) {
		if int64(perRealm[realm]) != want {
			out = append(out, failTable(chk002, "realm/realm_nodes", "realm %s has %d nodes, want %d", realm, perRealm[realm], want))
		}
	}
	return out
}

// checkEquipment is CFG-CHK-003: slot, template, set and unique counts; a
// weapon template for every class in every realm; the slots' base EPU adds
// up to set_base_epu; set thresholds reachable; every unique listed by a
// source of its realm.
func checkEquipment(c *Context) []Finding {
	var out []Finding
	for _, x := range []struct{ table, target string }{
		{"item/slots", "slots"}, {"item/equipment_templates", "equipment_templates"},
		{"set/sets", "sets"}, {"set/unique_items", "unique_items"},
	} {
		if c.loaded(x.table) {
			out = append(out, c.countTarget(chk003, x.table, x.target, len(c.rows(x.table)))...)
		}
	}
	out = append(out, c.classWeapons()...)
	out = append(out, c.baseBudget()...)
	out = append(out, c.setThresholds()...)
	out = append(out, c.uniqueSources()...)
	out = append(out, c.effectPricing()...)
	out = append(out, c.sourceReachability()...)
	return out
}

func (c *Context) classWeapons() []Finding {
	if !c.loaded("item/equipment_templates") || !c.loaded("item/slots") || !c.loaded("class/classes") {
		return nil
	}
	weaponSlots := map[string]bool{}
	for _, s := range c.rows("item/slots") {
		if str(s.Data, "class_restriction") == "CLASS_WEAPON" {
			weaponSlots[str(s.Data, "slot_id")] = true
		}
	}
	have := map[string]bool{}
	realms := map[string]bool{}
	for _, t := range c.rows("item/equipment_templates") {
		realm := str(t.Data, "realm_band")
		realms[realm] = true
		if !weaponSlots[str(t.Data, "slot_id")] {
			continue
		}
		for _, cl := range strs(list(t.Data, "allowed_classes")) {
			have[realm+"|"+cl] = true
		}
	}
	if c.loaded("realm/realms") {
		for _, r := range c.rows("realm/realms") {
			realms[str(r.Data, "realm_id")] = true
		}
	}
	var out []Finding
	for _, realm := range sortedKeys(realms) {
		for _, cl := range c.rows("class/classes") {
			id := str(cl.Data, "class_id")
			if !have[realm+"|"+id] {
				out = append(out, failTable(chk003, "item/equipment_templates", "realm %s has no weapon template for class %s", realm, id))
			}
		}
	}
	return out
}

func (c *Context) baseBudget() []Finding {
	if !c.loaded("item/slots") || !c.loaded("affix/budgets") {
		return nil
	}
	var sum int64
	for _, s := range c.rows("item/slots") {
		epu := obj(s.Data, "base_epu")
		for _, k := range []string{"attack_epu", "hp_epu", "defense_epu"} {
			v, _ := intv(epu, k)
			sum += v
		}
	}
	var out []Finding
	for _, b := range c.rows("affix/budgets") {
		if want, _ := intv(b.Data, "set_base_epu"); want != sum {
			out = append(out, fail(chk003, b, "/set_base_epu", "set_base_epu %d, but the slots' base_epu add up to %d", want, sum))
		}
	}
	return out
}

func (c *Context) setThresholds() []Finding {
	var out []Finding
	for _, s := range c.rows("set/sets") {
		pieces, _ := intv(s.Data, "piece_count")
		if n := int64(len(list(s.Data, "member_slot_ids"))); n < pieces {
			pieces = n
		}
		for i, th := range list(s.Data, "thresholds") {
			need, _ := intv(th.(map[string]any), "piece_count")
			if need > pieces {
				out = append(out, fail(chk003, s, fmt.Sprintf("/thresholds/%d/piece_count", i), "set %s threshold %d pieces is unreachable (at most %d)", rowID(s), need, pieces))
			}
		}
	}
	return out
}

func (c *Context) uniqueSources() []Finding {
	if !c.loaded("set/unique_items") {
		return nil
	}
	if !c.loaded("set/sources") {
		// Sources list monsters, entered with them (P0-D10): warn in
		// development, block at publication.
		f := failTable(chk003, "set/sources", "set/sources has no data yet: unique sources not checked")
		f.Blocking = c.Release
		return []Finding{f}
	}
	realmsOf := map[string][]string{}
	for _, src := range c.rows("set/sources") {
		for _, u := range strs(list(src.Data, "unique_ids")) {
			realmsOf[u] = append(realmsOf[u], str(src.Data, "realm_band"))
		}
	}
	var out []Finding
	for _, u := range c.rows("set/unique_items") {
		id, realm := str(u.Data, "unique_id"), str(u.Data, "realm_band")
		switch {
		case len(realmsOf[id]) == 0:
			out = append(out, fail(chk003, u, "", "unique %s has no legal source in set/sources", id))
		case !slices.Contains(realmsOf[id], realm):
			out = append(out, fail(chk003, u, "/realm_band", "unique %s (realm %s) is only listed by sources of %v", id, realm, realmsOf[id]))
		}
	}
	return out
}

// checkSouls is CFG-CHK-004: species and abilities (each species' ability is
// a skill owned by it), fusion never reaches a top quality, and no bound
// source category may hold a top quality.
func checkSouls(c *Context) []Finding {
	var out []Finding
	species := c.rows("soul/soul_species")
	if c.loaded("soul/soul_species") {
		out = append(out, c.countTarget(chk004, "soul/soul_species", "soul_species", len(species))...)
		out = append(out, c.abilities(species)...)
	}
	top := c.Targets.TopQualities
	for _, r := range c.rows("soul/soul_craft_rules") {
		if q := str(r.Data, "to_quality_id"); slices.Contains(top, q) {
			out = append(out, fail(chk004, r, "/to_quality_id", "fusion produces %s; top qualities %v come only from wild drops", q, top))
		}
	}
	for _, r := range c.rows("soul/soul_quality_rules") {
		maxq := obj(r.Data, "max_quality_by_source_category")
		for _, cat := range c.Targets.BoundSoulCategories {
			if q := str(maxq, cat); slices.Contains(top, q) {
				out = append(out, fail(chk004, r, "/max_quality_by_source_category/"+cat, "bound category %s may reach %s (top pool)", cat, q))
			}
		}
	}
	return out
}

func (c *Context) abilities(species []gamedata.Row) []Finding {
	owner := map[string]string{}
	var out []Finding
	if c.loaded("skill/skills") {
		n := 0
		for _, s := range c.rows("skill/skills") {
			if o := str(s.Data, "soul_owner"); o != "" {
				owner[str(s.Data, "skill_id")] = o
				n++
			}
		}
		out = append(out, c.countTarget(chk004, "skill/skills", "soul_abilities", n)...)
	}
	seen := map[string]string{}
	for _, sp := range species {
		id, ab := str(sp.Data, "species_id"), str(sp.Data, "active_skill_id")
		if prev, dup := seen[ab]; dup {
			out = append(out, fail(chk004, sp, "/active_skill_id", "species %s shares ability %s with %s", id, ab, prev))
		}
		seen[ab] = id
		if c.loaded("skill/skills") && owner[ab] != id {
			out = append(out, fail(chk004, sp, "/active_skill_id", "ability %s of species %s is not a skill owned by it (soul_owner %q)", ab, id, owner[ab]))
		}
	}
	return out
}

// checkMonsters is CFG-CHK-005: region monsters and team bosses (by rank)
// and loot profile references. Behaviour and map references are pending.
// EmptyLootProfileID is the explicit empty loot placeholder of P1 (DEC-2026-135②).
const EmptyLootProfileID = gamedata.EmptyLootProfileID

func checkMonsters(c *Context) []Finding {
	if !c.loaded("monster/monster_templates") {
		return nil
	}
	var region, boss int
	profiles := map[string]bool{}
	for _, p := range c.Snap.TableRows("loot/loot_profiles") {
		profiles[rowID(p)] = true
	}
	var out []Finding
	for _, m := range c.rows("monster/monster_templates") {
		if isDevOnly(m.Data) {
			// The dev training monster (P1-C14 e2e): not one of the counted
			// templates, never published, so its empty loot never blocks.
			out = append(out, devOnlyScope(chk005, m, "monster template")...)
			if p := str(m.Data, "loot_profile_id"); !profiles[p] {
				out = append(out, fail(chk005, m, "/loot_profile_id", "monster %s: loot profile %q not found", rowID(m), p))
			}
			continue
		}
		switch {
		case isTutorialOnly(m.Data), isQuestPersonal(m.Data):
			// The tutorial fox (ISS-330) and the personal quest units'
			// templates (P2-A20): variants, not among the 40 regional
			// monsters; they load everywhere and need their loot profile.
		case slices.Contains(c.Targets.TeamBossRanks, str(m.Data, "rank")):
			boss++
		default:
			region++
		}
		if p := str(m.Data, "loot_profile_id"); !profiles[p] {
			out = append(out, fail(chk005, m, "/loot_profile_id", "monster %s: loot profile %q not found", rowID(m), p))
		}
		if str(m.Data, "loot_profile_id") == EmptyLootProfileID {
			// Empty drops until P2 fills them in: warn in development, block
			// at publication (DEC-2026-135②; not decided by stage number).
			f := fail(chk005, m, "/loot_profile_id", "monster %s: loot profile %s is the empty placeholder, P2 fills in the drops (DEC-2026-135)", rowID(m), EmptyLootProfileID)
			f.Blocking = c.Release
			out = append(out, f)
		}
	}
	out = append(out, c.countTarget(chk005, "monster/monster_templates", "region_monsters", region)...)
	out = append(out, c.countTarget(chk005, "monster/monster_templates", "team_bosses", boss)...)
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
