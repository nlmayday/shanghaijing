package check

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

const (
	chk008 = "CFG-CHK-008"
	chk009 = "CFG-CHK-009"
	chk010 = "CFG-CHK-010"
	chk012 = "CFG-CHK-012"
	chk015 = "CFG-CHK-015"
	chk017 = "CFG-CHK-017"
	chk018 = "CFG-CHK-018"
	chk019 = "CFG-CHK-019"
	chk022 = "CFG-CHK-022"
	chk025 = "CFG-CHK-025"
	chk026 = "CFG-CHK-026"
)

// questCycles reports prerequisite cycles in quest/quests (the quest part
// of CFG-CHK-001).
func (c *Context) questCycles() []Finding {
	rows := c.rows("quest/quests")
	pre := map[string][]string{}
	byID := map[string]gamedata.Row{}
	for _, r := range rows {
		id := str(r.Data, "quest_id")
		pre[id] = strs(list(r.Data, "prerequisites"))
		byID[id] = r
	}
	const (
		unseen = iota
		active
		done
	)
	state := map[string]int{}
	var out []Finding
	var visit func(id string, path []string)
	visit = func(id string, path []string) {
		state[id] = active
		path = append(path, id)
		for _, p := range pre[id] {
			switch state[p] {
			case active:
				i := slices.Index(path, p)
				out = append(out, fail(chk001, byID[id], "/prerequisites", "quest prerequisite cycle: %s → %s", strings.Join(path[i:], " → "), p))
			case unseen:
				if _, ok := pre[p]; ok {
					visit(p, path)
				}
			}
		}
		state[id] = done
	}
	for _, id := range sortedKeys(pre) {
		if state[id] == unseen {
			visit(id, nil)
		}
	}
	return out
}

// checkQuests is CFG-CHK-008: main and side quest counts by type, bounty
// templates and trials, and no reward bundle shared by two quests.
func checkQuests(c *Context) []Finding {
	var out []Finding
	if c.loaded("quest/quests") {
		qt := c.Targets.QuestTypes
		var main, side int
		owner := map[string]string{}
		for _, r := range c.rows("quest/quests") {
			switch str(r.Data, "type") {
			case qt.Main:
				main++
			case qt.Side:
				side++
			}
			b := str(r.Data, "reward_bundle_id")
			if b == "" {
				continue
			}
			if prev, dup := owner[b]; dup {
				out = append(out, fail(chk008, r, "/reward_bundle_id", "reward bundle %s used by %s and %s", b, prev, rowID(r)))
				continue
			}
			owner[b] = rowID(r)
		}
		if c.questScope() {
			out = append(out, c.scopedQuests()...)
		} else {
			out = append(out, c.countTarget(chk008, "quest/quests", "main_quests", main)...)
			out = append(out, c.countTarget(chk008, "quest/quests", "side_quests", side)...)
		}
	}
	if c.loaded("quest/bounty_template") {
		out = append(out, c.countTarget(chk008, "quest/bounty_template", "bounty_quests", len(c.rows("quest/bounty_template")))...)
	}
	if c.loaded("quest/trial_definition") {
		out = append(out, c.countTarget(chk008, "quest/trial_definition", "trials", len(c.rows("quest/trial_definition")))...)
	}
	return out
}

// questScope reports whether the stage scope list names quests (P2-D07).
func (c *Context) questScope() bool { return c.Scope != nil && len(c.Scope.Quests) > 0 }

// scopedQuests checks quest/quests against the stage scope list: every
// listed quest is configured, every configured quest is listed.
func (c *Context) scopedQuests() []Finding {
	var out []Finding
	have := map[string]bool{}
	for _, r := range c.rows("quest/quests") {
		id := str(r.Data, "quest_id")
		have[id] = true
		if !slices.Contains(c.Scope.Quests, id) {
			out = append(out, fail(chk008, r, "/quest_id", "quest %s is not in the stage scope quests", id))
		}
	}
	for _, id := range c.Scope.Quests {
		if !have[id] {
			out = append(out, failTable(chk008, "quest/quests", "stage scope quest %s is not configured", id))
		}
	}
	return out
}

// mapCircles resolves point IDs in the map source of mapID; unknown IDs
// are CFG-X-MAP-REFS findings, not repeated here.
func (c *Context) mapCircles(mapID string, ids []string) map[string]mapsrc.Circle {
	out := map[string]mapsrc.Circle{}
	m, ok := c.Maps.Map(mapID)
	if !ok {
		return out
	}
	for _, id := range ids {
		if ci, ok := m.Circle(id); ok {
			out[id] = ci
		}
	}
	return out
}

// checkWorld is CFG-CHK-009: region and cave counts; with the map sources
// loaded (shj-cfg check), respawn and extraction points lie inside their map
// and do not overlap the monster spawn circles configured for that map.
func checkWorld(c *Context) []Finding {
	var out []Finding
	if c.loaded("world/regions") {
		// The neutral hub (山海城, ISS-300③) is not one of the five regions.
		regions := 0
		for _, r := range c.rows("world/regions") {
			if hub, _ := r.Data["hub"].(bool); !hub {
				regions++
			}
		}
		out = append(out, c.countTarget(chk009, "world/regions", "regions", regions)...)
	}
	if c.loaded("world/instance_rules") {
		caves := 0
		for _, r := range c.rows("world/instance_rules") {
			if str(r.Data, "instance_type") == "CAVE" {
				caves++
			}
		}
		out = append(out, c.countTarget(chk009, "world/instance_rules", "caves", caves)...)
	}
	if c.Maps == nil {
		return out
	}
	for _, m := range c.rows("world/maps") {
		out = append(out, c.mapPoints(m)...)
	}
	return out
}

func (c *Context) mapPoints(m gamedata.Row) []Finding {
	var out []Finding
	mapID := str(m.Data, "map_id")
	src, ok := c.Maps.Map(mapID)
	if !ok {
		return nil
	}
	spawns := map[string]mapsrc.Circle{}
	for _, g := range c.rows("world/spawn_groups") {
		if str(g.Data, "map_id") == mapID {
			for id, ci := range c.mapCircles(mapID, strs(list(g.Data, "points"))) {
				spawns[id] = ci
			}
		}
	}
	for _, field := range []string{"respawn_refs", "extraction_refs"} {
		ids := strs(list(m.Data, field))
		pts := c.mapCircles(mapID, ids)
		for _, id := range ids {
			p, ok := pts[id]
			if !ok {
				continue
			}
			if p.X < 0 || p.Y < 0 || p.X > src.SizeMM[0] || p.Y > src.SizeMM[1] {
				out = append(out, fail(chk009, m, "/"+field, "point %s lies outside the map bounds", id))
			}
			for _, sid := range sortedIDs(spawns) {
				s := spawns[sid]
				dx, dy, rr := p.X-s.X, p.Y-s.Y, p.R+s.R
				if dx*dx+dy*dy < rr*rr {
					out = append(out, fail(chk009, m, "/"+field, "point %s overlaps monster spawn point %s", id, sid))
				}
			}
		}
	}
	return out
}

func sortedIDs(m map[string]mapsrc.Circle) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// checkNPCs is CFG-CHK-010: service NPC count, service references, offers
// whose goods and shop exist, a reset period for every purchase limit, and a
// realm tier for every item-realm-priced offer.
func checkNPCs(c *Context) []Finding {
	var out []Finding
	// With a stage roster (ISS-398⑤⑥) CFG-X-STAGE-SCOPE checks the stage's
	// service NPCs one by one; the whole game's 35 is 尚无数据 (noDataNPCs).
	if c.loaded("npc/npcs") && (c.Scope == nil || len(c.Scope.PlannedServiceNPCs) == 0) {
		out = append(out, c.countTarget(chk010, "npc/npcs", "service_npcs", len(c.rows("npc/npcs")))...)
	}
	ix := c.buildIndex()
	for _, n := range c.rows("npc/npcs") {
		for _, s := range strs(list(n.Data, "service_ids")) {
			if c.loaded("npc/shops") && !ix.has("npc/shops", "id", s) {
				out = append(out, fail(chk010, n, "/service_ids", "service %q not found", s))
			}
		}
	}
	for _, o := range c.rows("npc/offers") {
		if it := str(o.Data, "item_id"); c.loaded("item/item_templates") && !ix.has("item/item_templates", "id", it) {
			out = append(out, fail(chk010, o, "/item_id", "goods %q not found in item/item_templates", it))
		}
		if sh := str(o.Data, "shop_id"); c.loaded("npc/shops") && !ix.has("npc/shops", "id", sh) {
			out = append(out, fail(chk010, o, "/shop_id", "shop %q not found", sh))
		}
		if o.Data["limit"] != nil && str(o.Data, "reset") == "" {
			out = append(out, fail(chk010, o, "/reset", "offer %s has a purchase limit without a reset period", rowID(o)))
		}
		if str(o.Data, "r_source") == "ITEM_REALM_TIER" {
			if _, ok := intv(o.Data, "realm_tier"); !ok {
				out = append(out, fail(chk010, o, "/realm_tier", "offer %s is priced by item realm tier but has no realm_tier", rowID(o)))
			}
		}
	}
	return out
}

// noDataNPCs is the 尚无数据 note of CFG-CHK-010 under a stage roster: the
// check_targets count is the whole game's service NPCs (06_data/04§9.3:
// 五区 23＋山海城 12), the stage holds only its roster.
func noDataNPCs(c *Context) []string {
	if len(c.Scope.PlannedServiceNPCs) == 0 {
		return nil
	}
	want, ok := c.Targets.Count("service_npcs")
	if !ok {
		return nil
	}
	return []string{fmt.Sprintf("service_npcs：本阶段名单 %d 个（stage_scope planned_service_npcs，由 CFG-X-STAGE-SCOPE 逐个核对），全游戏目标 %d，其余尚无数据（npc/npcs）",
		len(c.Scope.PlannedServiceNPCs), want)}
}

// checkSKUs is CFG-CHK-012: every SKU names its regions, a price for each,
// and a refund policy. Minor rules and approval versions have no field yet.
func checkSKUs(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("commerce/sku") {
		regions := strs(list(r.Data, "region"))
		if len(regions) == 0 {
			out = append(out, fail(chk012, r, "/region", "SKU %s has no region", rowID(r)))
		}
		price := obj(r.Data, "price")
		for _, reg := range regions {
			if _, ok := price[reg].(int64); !ok {
				out = append(out, fail(chk012, r, "/price", "SKU %s has no price for region %s", rowID(r), reg))
			}
		}
		if r.Data["refund"] == nil {
			out = append(out, fail(chk012, r, "/refund", "SKU %s has no refund policy", rowID(r)))
		}
	}
	return out
}

var bundleResources = []string{"cultivation_new", "spirit_stone_new", "material_new", "equipment_expected_value", "rare_asset_count"}

// checkBundles is CFG-CHK-015 (06_data/04§9.2).
func checkBundles(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("quest/reward_bundles") {
		hasRes := len(list(r.Data, "item_grants")) > 0
		for _, k := range bundleResources {
			if v, _ := intv(r.Data, k); v > 0 {
				hasRes = true
			}
		}
		if hasRes {
			for _, k := range []string{"budget_id", "expected_eligible_accounts", "expected_claim_rate", "budget_vector"} {
				if r.Data[k] == nil {
					out = append(out, fail(chk015, r, "/"+k, "resource bundle %s has no %s", rowID(r), k))
				}
			}
		}
		sub := r.Data["quest_sub_budget_id"]
		isQuest := slices.Contains(c.Targets.QuestBudgetIDs, str(r.Data, "budget_id"))
		switch {
		case isQuest && sub == nil:
			out = append(out, fail(chk015, r, "/quest_sub_budget_id", "quest bundle %s has no quest_sub_budget_id", rowID(r)))
		case isQuest && sub != "NONE" && !slices.Contains(c.Targets.QuestSubBudgets, str(r.Data, "quest_sub_budget_id")):
			out = append(out, fail(chk015, r, "/quest_sub_budget_id", "quest_sub_budget_id %v is not one of %v or NONE", sub, c.Targets.QuestSubBudgets))
		case !isQuest && sub != nil:
			out = append(out, fail(chk015, r, "/quest_sub_budget_id", "non-quest bundle %s must leave quest_sub_budget_id empty", rowID(r)))
		}
		if sub == "NONE" {
			vec := obj(r.Data, "budget_vector")
			for _, k := range sortedKeys(vec) {
				if v, _ := vec[k].(int64); v != 0 {
					out = append(out, fail(chk015, r, "/budget_vector/"+k, "tribulation-token bundle %s: budget_vector.%s must be 0, got %d", rowID(r), k, v))
				}
			}
		}
	}
	return out
}

// checkTyped is CFG-CHK-017: fields declared with x-when are required for
// the listed discriminator values and must be absent otherwise; every
// state_machine_ref resolves against the state-machine list.
func checkTyped(c *Context) []Finding {
	var out []Finding
	for _, name := range c.Snap.Tables() {
		tb, ok := c.Schemas.Table(name)
		if !ok {
			continue
		}
		for _, r := range c.Snap.TableRows(name) {
			for _, v := range tb.WhenViolations(r.Data) {
				out = append(out, fail(chk017, r, v.Path, "%s", v.Message))
			}
			for _, ref := range tb.Refs(r.Data) {
				if ref.Kind == schema.RefStateMachine && !slices.Contains(c.StateMachines, ref.Value) {
					out = append(out, fail(chk017, r, ref.Path, "state_machine_ref %s is not in %s", ref.Value, StateMachinesFile))
				}
			}
		}
	}
	return out
}

// checkPaid is CFG-CHK-018: paid SKUs, the monthly pass and public
// blessings hold no resource, drop, luck or combat field, and paid
// cultivation goes only through the pass's CULT-PASS bonus and offline cap.
func checkPaid(c *Context) []Finding {
	var out []Finding
	for _, table := range []string{"commerce/sku", "commerce/monthly_pass", "commerce/public_blessing"} {
		allowed := []string{}
		if table == "commerce/monthly_pass" {
			allowed = c.Targets.PassCultivation
		}
		for _, r := range c.rows(table) {
			for _, k := range keysOf(r.Data, "") {
				field := k[strings.LastIndex(k, "/")+1:]
				if metaFields[field] {
					continue
				}
				if bad := c.forbiddenPaid(field, allowed, k); bad != "" {
					out = append(out, fail(chk018, r, k, "%s: paid content may not carry %s", field, bad))
				}
			}
			if table == "commerce/monthly_pass" {
				if b := str(obj(r.Data, "cultivation_bonus"), "budget_id"); b != c.Targets.Accounts.Pass {
					out = append(out, fail(chk018, r, "/cultivation_bonus/budget_id", "paid cultivation must use %s, got %s", c.Targets.Accounts.Pass, b))
				}
			}
		}
	}
	return out
}

var metaFields = map[string]bool{"id": true, "schema_version": true, "content_version": true, "status": true,
	"display_name_key": true, "owner_role": true, "effective_at": true, "expires_at": true, "environment_scope": true,
	"server_scope": true, "tags": true, "change_id": true}

func (c *Context) forbiddenPaid(field string, allowed []string, path string) string {
	for _, a := range allowed {
		if strings.HasPrefix(strings.TrimPrefix(path, "/"), a) {
			return ""
		}
	}
	if strings.Contains(field, "cultivation") {
		return "a cultivation source other than the monthly pass bonus and offline cap"
	}
	for _, p := range c.Targets.ForbiddenPaid {
		if strings.Contains(field, p) {
			return "a " + p + " field"
		}
	}
	return ""
}

func keysOf(v any, at string) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var out []string
	for _, k := range sortedKeys(m) {
		out = append(out, at+"/"+k)
		out = append(out, keysOf(m[k], at+"/"+k)...)
	}
	return out
}

// checkAntiCheat is CFG-CHK-019.
func checkAntiCheat(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("govern/anti_cheat_rules") {
		ws := list(r.Data, "speed_windows")
		actions := map[string]bool{}
		for _, w := range ws {
			m, _ := w.(map[string]any)
			actions[str(m, "action")] = true
		}
		if int64(len(ws)) < c.Targets.MinSpeedWindows || !actions["SIGNAL"] || !actions["DISCONNECT"] {
			out = append(out, fail(chk019, r, "/speed_windows", "speed_windows needs at least %d tiers including SIGNAL and DISCONNECT, got %d", c.Targets.MinSpeedWindows, len(ws)))
		}
		if r.Data["auto_punish"] != false {
			out = append(out, fail(chk019, r, "/auto_punish", "auto_punish must be false"))
		}
	}
	return out
}

// paramInt resolves a param reference to an integer (a list counts its items).
func (c *Context) paramInt(ref string) (int64, bool) {
	p, err := c.Snap.ResolveParam(ref)
	if err != nil {
		return 0, false
	}
	switch v := p.Value.(type) {
	case int64:
		return v, true
	case []any:
		return int64(len(v)), true
	}
	return 0, false
}

// checkCapacity is CFG-CHK-022.
func checkCapacity(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("account/inventory_rules") {
		if r.Data["achievement_grants_capacity"] != false {
			out = append(out, fail(chk022, r, "/achievement_grants_capacity", "achievements may not grant capacity"))
		}
		for _, k := range []string{"bag", "character_warehouse"} {
			out = append(out, c.growingCapacity(r, k)...)
		}
	}
	for _, r := range c.rows("eco/market_rules") {
		lc := obj(r.Data, "listing_cap")
		base, ok1 := c.paramInt(str(lc, "base_ref"))
		bt, ok2 := c.paramInt(str(lc, "breakthrough_bonus_ref"))
		pass, ok3 := c.paramInt(str(lc, "pass_bonus_ref"))
		maxv, ok4 := c.paramInt(str(lc, "max_ref"))
		if ok1 && ok2 && ok3 && ok4 && base+bt+pass > maxv {
			out = append(out, fail(chk022, r, "/listing_cap", "listing_cap base %d + breakthrough %d + pass %d exceeds max %d", base, bt, pass, maxv))
		}
	}
	return out
}

func (c *Context) growingCapacity(r gamedata.Row, k string) []Finding {
	g := obj(r.Data, k)
	var out []Finding
	paid := str(g, "paid_extension_ref")
	for _, f := range []string{"base_slots_ref", "breakthrough_bonus_slots_ref", "free_max_ref"} {
		if paid != "" && str(g, f) == paid {
			out = append(out, fail(chk022, r, "/"+k+"/paid_extension_ref", "%s: paid_extension_ref reuses the free %s", k, f))
		}
	}
	base, ok1 := c.paramInt(str(g, "base_slots_ref"))
	bonus, ok2 := c.paramInt(str(g, "breakthrough_bonus_slots_ref"))
	nodes, ok3 := c.paramInt(str(g, "breakthrough_nodes_ref"))
	maxv, ok4 := c.paramInt(str(g, "free_max_ref"))
	if ok1 && ok2 && ok3 && ok4 && base+bonus*nodes > maxv {
		out = append(out, fail(chk022, r, "/"+k+"/free_max_ref", "%s: base %d + %d breakthroughs × %d exceeds free_max %d", k, base, nodes, bonus, maxv))
	}
	return out
}

// checkSpawnAndInstances is CFG-CHK-025.
func checkSpawnAndInstances(c *Context) []Finding {
	var out []Finding
	devMonsters := devOnlyMonsters(c)
	nodeRanges := monsterNodeRanges(c)
	for _, g := range c.rows("world/spawn_groups") {
		if str(g.Data, "budget_id") == "" {
			out = append(out, fail(chk025, g, "/budget_id", "spawn pool %s has no budget_id", rowID(g)))
		}
		b := obj(g.Data, "budget")
		if b["scale_with_population"] != false {
			out = append(out, fail(chk025, g, "/budget/scale_with_population", "spawn budget must not scale with population"))
		}
		if str(b, "on_exhausted") != "DEFER" {
			out = append(out, fail(chk025, g, "/budget/on_exhausted", "exhausted spawn budget must DEFER"))
		}
		out = append(out, devOnlyPool(g, devMonsters)...)
		out = append(out, spawnNodeInRange(g, nodeRanges)...)
	}
	want := map[string]string{"CAVE": "EXTRACT_AS_SAFE", "TEAM_BOSS": "CLOSE"}
	for _, r := range c.rows("world/instance_rules") {
		for _, k := range []string{"time_limit_ms_ref", "empty_destroy_ms_ref", "on_timeout"} {
			if str(r.Data, k) == "" {
				out = append(out, fail(chk025, r, "/"+k, "instance rule %s has no %s", rowID(r), k))
			}
		}
		if w, ok := want[str(r.Data, "instance_type")]; ok && str(r.Data, "on_timeout") != "" && str(r.Data, "on_timeout") != w {
			out = append(out, fail(chk025, r, "/on_timeout", "instance rule %s: %s instances end with %s", rowID(r), str(r.Data, "instance_type"), w))
		}
	}
	return out
}

// devEnvs are the environments a dev_only row may apply to.
var devEnvs = map[string]bool{"dev": true, "test": true}

// isDevOnly reports a row tagged dev_only.
func isDevOnly(d map[string]any) bool {
	return slices.Contains(strs(list(d, "tags")), "dev_only")
}

// isTutorialOnly reports a row tagged tutorial_only (the tutorial fox and
// its pool, ISS-330).
func isTutorialOnly(d map[string]any) bool {
	return slices.Contains(strs(list(d, "tags")), "tutorial_only")
}

// devOnlyScope: a row tagged dev_only (a pool or monster template of the
// dev training spot) must name an environment_scope of dev and test only.
func devOnlyScope(check string, g gamedata.Row, kind string) []Finding {
	scope := strs(list(g.Data, "environment_scope"))
	ok := len(scope) > 0
	for _, e := range scope {
		ok = ok && devEnvs[e]
	}
	if !ok {
		return []Finding{fail(check, g, "/environment_scope", "dev_only %s %s must apply to dev and test only, has %v", kind, rowID(g), scope)}
	}
	return nil
}

// devOnlyPool: a pool tagged dev_only (the dev training spot) must name an
// environment_scope of dev and test only, and training_dummies belong on
// dev_only pools alone — a formal environment must never load either.
// A pool that is not dev_only must not name a dev_only monster template
// either (devOnlyMonsters), or the monster would load through it.
func devOnlyPool(g gamedata.Row, devMonsters map[string]bool) []Finding {
	devOnly := isDevOnly(g.Data)
	if _, dummies := g.Data["training_dummies"]; dummies && !devOnly {
		return []Finding{fail(chk025, g, "/training_dummies", "pool %s has training_dummies but is not tagged dev_only", rowID(g))}
	}
	if !devOnly {
		var out []Finding
		for _, m := range strs(list(g.Data, "monster_pool")) {
			if devMonsters[m] {
				out = append(out, fail(chk025, g, "/monster_pool", "pool %s is not dev_only but names the dev_only monster %s", rowID(g), m))
			}
		}
		return out
	}
	return devOnlyScope(chk025, g, "pool")
}

// monsterNodeRanges are the monster templates' [node_lo, node_hi].
func monsterNodeRanges(c *Context) map[string][2]int64 {
	out := map[string][2]int64{}
	for _, m := range c.rows("monster/monster_templates") {
		lo, _ := m.Data["node_lo"].(int64)
		hi, _ := m.Data["node_hi"].(int64)
		out[rowID(m)] = [2]int64{lo, hi}
	}
	return out
}

// spawnNodeInRange: a pool's spawn_node (02_requirements/10 §2: the spawn
// node is configured; 总指挥 2026-12-26) lies within [node_lo, node_hi] of
// every monster the pool names, or the world refuses the pool.
func spawnNodeInRange(g gamedata.Row, ranges map[string][2]int64) []Finding {
	n, ok := g.Data["spawn_node"].(int64)
	if !ok {
		return nil
	}
	var out []Finding
	for _, m := range strs(list(g.Data, "monster_pool")) {
		r, known := ranges[m]
		if known && (n < r[0] || n > r[1]) {
			out = append(out, fail(chk025, g, "/spawn_node", "pool %s spawn_node %d outside %s's nodes %d–%d", rowID(g), n, m, r[0], r[1]))
		}
	}
	return out
}

// devOnlyMonsters are the monster template IDs tagged dev_only.
func devOnlyMonsters(c *Context) map[string]bool {
	out := map[string]bool{}
	for _, m := range c.rows("monster/monster_templates") {
		if isDevOnly(m.Data) {
			out[rowID(m)] = true
		}
	}
	return out
}

var sanctionLimits = []string{"mute_frontline_max_ms_ref", "mute_max_ms_ref", "auto_risk_restriction_max_ms_ref",
	"readonly_freeze_max_ms_ref", "suspend_max_ms_ref", "asset_freeze_max_ms_ref"}

// checkSanctionsAndComp is CFG-CHK-026.
func checkSanctionsAndComp(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("govern/sanction_limits") {
		vals := map[string]int64{}
		for _, k := range sanctionLimits {
			v, ok := c.paramInt(str(r.Data, k))
			if !ok || v <= 0 {
				out = append(out, fail(chk026, r, "/"+k, "%s must resolve to a positive duration", k))
				continue
			}
			vals[k] = v
		}
		if f, m := vals["mute_frontline_max_ms_ref"], vals["mute_max_ms_ref"]; f > 0 && m > 0 && f > m {
			out = append(out, fail(chk026, r, "/mute_frontline_max_ms_ref", "mute_frontline_max_ms %d exceeds mute_max_ms %d", f, m))
		}
	}
	for _, r := range c.rows("liveops/comp_policy") {
		if r.Data["manual_amount"] != false {
			out = append(out, fail(chk026, r, "/manual_amount", "standard compensation may not take a manual amount"))
		}
		if b := str(r.Data, "budget_id"); b != "BUD-COMP" {
			out = append(out, fail(chk026, r, "/budget_id", "compensation must book to BUD-COMP, got %s", b))
		}
		p, err := c.Snap.ResolveParam(str(r.Data, "unit_reward_ref"))
		if err != nil {
			continue // reported by CFG-CHK-001
		}
		m, _ := p.Value.(map[string]any)
		for _, k := range sortedKeys(m) {
			if v, _ := m[k].(int64); v != 0 && !slices.Contains(c.Targets.CompComponents, k) {
				out = append(out, fail(chk026, r, "/unit_reward_ref", "standard compensation component %s must be 0 (only %v)", k, c.Targets.CompComponents))
			}
		}
	}
	return out
}
