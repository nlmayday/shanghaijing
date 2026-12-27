package schema

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P2-S02: configuration schema increments for phase 2. Each new or filled
// table has a minimal valid example (checked generically by TestRepoExamples*)
// and the error cases below must be rejected.

var p2s02Tables = []string{
	"item/item_templates",
	"npc/recall_rules",
	"quest/tutorial_flows",
	"quest/tutorial_steps",
	"realm/temp_breakthrough",
	"world/landmarks",
	"world/hazard_zones",
	"world/portals",
	"quest/objectives",
	"quest/dialogue_refs",
	"ux/settings",
}

func TestP2S02TablesDeclared(t *testing.T) {
	reg := repoRegistry(t)
	names := reg.TableNames()
	for _, n := range p2s02Tables {
		if !slices.Contains(names, n) {
			t.Errorf("table %s has no schema", n)
			continue
		}
		tb, _ := reg.Table(n)
		if len(tb.RequiredFields()) == 0 {
			t.Errorf("table %s is still a metadata-only skeleton", n)
		}
	}
}

// rowCaseAt validates the example of table with row i changed by mutate.
func rowCaseAt(t *testing.T, reg *Registry, table string, i int, mutate func(r map[string]any)) []Issue {
	t.Helper()
	tb, ok := reg.Table(table)
	if !ok {
		t.Fatalf("no table %s", table)
	}
	file, doc := exampleFor(t, table)
	broken := cloneDoc(doc.(map[string]any))
	rows := broken["rows"].([]any)
	if i >= len(rows) {
		t.Fatalf("example of %s has %d rows, case wants row %d", table, len(rows), i)
	}
	mutate(rows[i].(map[string]any))
	return tb.ValidateDoc(file, broken)
}

func del(keys ...string) func(map[string]any) {
	return func(r map[string]any) {
		for _, k := range keys {
			delete(r, k)
		}
	}
}

func both(fs ...func(map[string]any)) func(map[string]any) {
	return func(r map[string]any) {
		for _, f := range fs {
			f(r)
		}
	}
}

type rowEdit struct {
	name, table string
	row         int
	mut         func(map[string]any)
}

func TestP2S02RejectsWrongRows(t *testing.T) {
	reg := repoRegistry(t)
	bad := []rowEdit{
		// item_templates: row 0 hp potion, 1 return talisman, 2 material, 3 quest item.
		{"item category unknown", "item/item_templates", 2, set("category", "GEM")},
		{"item stack limit zero", "item/item_templates", 2, set("stack_limit_count", int64(0))},
		{"quest item tradable", "item/item_templates", 3, set("tradable", true)},
		{"quest item droppable", "item/item_templates", 3, set("droppable", true)},
		{"quest item in the bag", "item/item_templates", 3, set("container", "BAG")},
		{"quest item without owning quest", "item/item_templates", 3, del("quest_id")},
		{"quest item without cleanup rule", "item/item_templates", 3, del("on_quest_end")},
		{"bag item with a quest cleanup rule", "item/item_templates", 2, set("on_quest_end", "DELETE")},
		{"consumable without use kind", "item/item_templates", 0, del("use_kind")},
		{"potion without realm tier", "item/item_templates", 0, del("realm_tier")},
		{"potion realm tier 6", "item/item_templates", 0, set("realm_tier", int64(6))},
		{"potion without effect", "item/item_templates", 0, del("use_effect_id")},
		{"consumable outside the shared cooldown group", "item/item_templates", 0, set("cooldown_group", "PUBLIC")},
		{"consumable without cooldown", "item/item_templates", 0, del("cooldown_ms_ref")},
		{"return talisman without channel time", "item/item_templates", 1, del("channel_ms_ref")},
		{"material with a use kind", "item/item_templates", 2, set("use_kind", "RECOVER_HP")},
		{"bound item tradable", "item/item_templates", 0, set("tradable", true)},
		{"bound item sold back to the NPC", "item/item_templates", 0, set("sellable_to_npc", true)},
		{"bound policy unknown", "item/item_templates", 0, set("bound_policy", "ACCOUNT")},
		{"cooldown written as a literal", "item/item_templates", 0, set("cooldown_ms_ref", int64(30000))},
		// use_closed（暂未开放使用，等 P2-A16）只用于消耗品，且只能写 true。
		{"material marked use_closed", "item/item_templates", 2, set("use_closed", true)},
		{"use_closed written false", "item/item_templates", 0, set("use_closed", false)},

		// loot_profiles ownership and ground fields.
		{"after protection not public pickup", "loot/loot_profiles", 0, set("after_protection", "OWNER_ONLY")},
		{"protection literal", "loot/loot_profiles", 0, set("protection_ms_ref", int64(10000))},
		{"warning lead literal", "loot/loot_profiles", 0, set("expiry_warning_lead_ms_ref", int64(30000))},

		// inventory_rules: buyback overflow is first-in-first-out (DEC-2026-155).
		{"buyback overflow rejects the sale", "account/inventory_rules", 0, set("buyback_overflow_policy", "REJECT_SALE")},
		{"buyback overflow missing", "account/inventory_rules", 0, del("buyback_overflow_policy")},

		// npcs, shops, offers, transport, buyback.
		{"npc without map", "npc/npcs", 0, del("map_id")},
		{"npc stand marker uppercase", "npc/npcs", 0, set("stand_marker_id", "NPC_A")},
		{"shop type unknown", "npc/shops", 0, set("type", "AUCTION")},
		{"shop state requirement unknown", "npc/shops", 0, set("state_requirements", []any{"AT_NIGHT"})},
		{"supply shop without undo window", "npc/shops", 0, del("purchase_undo_window_ms_ref")},
		{"transport service with an undo window", "npc/shops", 1, set("purchase_undo_window_ms_ref", "param:NPC-SHOP-V1/undo_window_ms")},
		{"offer without version", "npc/offers", 0, del("offer_version")},
		{"offer version zero", "npc/offers", 0, set("offer_version", int64(0))},
		{"offer limit without reset", "npc/offers", 0, set("reset", nil)},
		{"offer limit without scope", "npc/offers", 0, del("limit_scope")},
		{"offer reset without limit", "npc/offers", 0, set("limit", nil)},
		{"offer limit scope unknown", "npc/offers", 0, set("limit_scope", "GUILD")},
		{"offer reset period unknown", "npc/offers", 0, set("reset", "HOURLY")},
		{"offer binding unknown", "npc/offers", 0, set("binding", "ACCOUNT")},
		{"potion offer without realm tier", "npc/offers", 0, del("realm_tier")},
		{"potion offer without max realm tier", "npc/offers", 0, del("max_realm_tier")},
		{"region priced offer with realm tier", "npc/offers", 1, set("realm_tier", int64(2))},
		{"offer price negative", "npc/offers", 0, set("base_price", int64(-1))},
		// transport: row 0 the fixed-fee return to the city (no discovery), row 1 a camp route.
		{"route without landmark requirement", "npc/transport", 1, del("requires_landmark_id")},
		{"route price source unknown", "npc/transport", 0, set("r_source", "PLAYER_REALM")},
		{"route blocked state unknown", "npc/transport", 0, set("blocked_states", []any{"SLEEPING"})},
		{"route waived reason unknown", "npc/transport", 0, set("fee_waived_for", []any{"VIP"})},
		// P2-B12: fee currency and destination risk are required.
		{"route without currency", "npc/transport", 0, del("currency_id")},
		{"route without risk", "npc/transport", 0, del("risk_id")},
		// ISS-280⑤: a TRANSPORT service lists its routes; other services don't.
		{"transport service without route_ids", "npc/shops", 1, del("route_ids")},
		{"transport service with empty route_ids", "npc/shops", 1, set("route_ids", []any{})},
		{"waystone service without route_ids", "npc/shops", 2, del("route_ids")},
		{"supply shop with route_ids", "npc/shops", 0, set("route_ids", []any{"route_qq_city"})},
		// ISS-280①: every region has a realm.
		{"region without realm", "world/regions", 0, del("region_realm")},
		// ISS-300③: the neutral hub (row 1) has no realm; hub is only true.
		{"hub with a realm", "world/regions", 1, set("region_realm", "lianqi")},
		{"hub written false", "world/regions", 0, set("hub", false)},
		// ISS-300③: a SHOP service names its tier_source; other services don't.
		{"supply shop without tier_source", "npc/shops", 0, del("tier_source")},
		{"supply shop tier_source unknown", "npc/shops", 0, set("tier_source", "NPC_REGION")},
		{"transport service with tier_source", "npc/shops", 1, set("tier_source", "REGION")},

		// recall_rules: row 0 hotkey, row 1 return talisman.
		{"recall kind unknown", "npc/recall_rules", 0, set("recall_kind", "PORTAL")},
		{"hotkey recall consumes an item", "npc/recall_rules", 0, set("consume_item_id", "item_return_talisman")},
		{"talisman recall consumes nothing", "npc/recall_rules", 1, set("consume_item_id", nil)},
		{"recall without channel time", "npc/recall_rules", 0, del("channel_ms_ref")},
		{"recall without interrupt cooldown", "npc/recall_rules", 0, del("interrupt_cooldown_ms_ref")},
		{"recall success cooldown dropped", "npc/recall_rules", 0, del("success_cooldown_ms_ref")},
		{"recall interrupt cause unknown", "npc/recall_rules", 0, set("interrupt_on", []any{"WEATHER"})},
		{"recall channel literal", "npc/recall_rules", 0, set("channel_ms_ref", int64(10000))},

		// quests and reward bundles.
		{"quest type unknown", "quest/quests", 0, set("type", "DAILY")},
		{"quest repeat unknown", "quest/quests", 0, set("repeat", "DAILY")},
		{"reward grant without item", "quest/reward_bundles", 0, func(r map[string]any) {
			delete(r["item_grants"].([]any)[0].(map[string]any), "item_id")
		}},
		{"reward grant amount zero", "quest/reward_bundles", 0, func(r map[string]any) {
			r["item_grants"].([]any)[0].(map[string]any)["amount"] = int64(0)
		}},
		{"reward grant delivery unknown", "quest/reward_bundles", 0, func(r map[string]any) {
			r["item_grants"].([]any)[0].(map[string]any)["delivery"] = "MAIL"
		}},
		{"reward entitlement kind unknown", "quest/reward_bundles", 0, func(r map[string]any) {
			r["entitlements"].([]any)[0].(map[string]any)["entitlement_kind"] = "GOLD"
		}},
		{"reward choice group with one option", "quest/reward_bundles", 0, func(r map[string]any) {
			g := r["choice_groups"].([]any)[0].(map[string]any)
			g["options"] = g["options"].([]any)[:1]
		}},

		// dialogue_refs.
		{"dialogue without speaker", "quest/dialogue_refs", 0, del("speaker_npc_id")},
		{"dialogue without skip flag", "quest/dialogue_refs", 0, del("skippable")},
		{"dialogue choice without outcome note", "quest/dialogue_refs", 1, func(r map[string]any) {
			delete(r["choices"].([]any)[0].(map[string]any), "affects_outcome")
		}},
		{"dialogue voice not a key", "quest/dialogue_refs", 0, set("voice_key", "Voice 1")},

		// tutorial flows and steps: flow 0 forced, 1 optional; step 0 forced, 1 optional.
		{"forced flow with an unlock node", "quest/tutorial_flows", 0, set("unlock_node", int64(3))},
		{"forced flow without time limit", "quest/tutorial_flows", 0, set("time_limit_ms_ref", nil)},
		{"forced flow without skip bundle", "quest/tutorial_flows", 0, set("skip_grant_bundle_id", nil)},
		{"forced flow without one-key skip", "quest/tutorial_flows", 0, set("skip_all_allowed", false)},
		{"optional flow without unlock node", "quest/tutorial_flows", 1, set("unlock_node", nil)},
		{"optional flow unlock node 21", "quest/tutorial_flows", 1, set("unlock_node", int64(21))},
		{"optional flow that cannot be skipped", "quest/tutorial_flows", 1, set("item_skip_allowed", false)},
		{"optional flow that cannot be replayed", "quest/tutorial_flows", 1, set("replayable", false)},
		{"optional flow with a skip bundle", "quest/tutorial_flows", 1, set("skip_grant_bundle_id", "qr_mq101")},
		{"optional flow with a penalty", "quest/tutorial_flows", 1, set("penalty_on_fail", "LOSE_PROGRESS")},
		{"flow mode unknown", "quest/tutorial_flows", 0, set("mode", "HINT_ONLY")},
		{"forced step without HUD list", "quest/tutorial_steps", 0, set("hud_elements", []any{})},
		{"forced step with unknown HUD element", "quest/tutorial_steps", 0, set("hud_elements", []any{"self", "minimap2"})},
		{"forced step with duplicate HUD element", "quest/tutorial_steps", 0, set("hud_elements", []any{"self", "self"})},
		{"optional step limiting the HUD", "quest/tutorial_steps", 1, set("hud_elements", []any{"self"})},
		{"step order zero", "quest/tutorial_steps", 0, set("order", int64(0))},
		{"step without telemetry event", "quest/tutorial_steps", 0, del("telemetry_event")},
		{"step recovery unknown", "quest/tutorial_steps", 0, set("recovery", "RESTART_GAME")},
		{"step highlight unknown", "quest/tutorial_steps", 0, set("highlights", []any{"POPUP"})},
		{"step world marker without map", "quest/tutorial_steps", 0, del("map_id")},
		{"step title not a text key", "quest/tutorial_steps", 0, set("title_key", "Move")},

		// temp breakthrough switch and unlock ids.
		{"switch enabled in production", "realm/temp_breakthrough", 0, set("environment_scope", []any{"dev", "production"})},
		{"switch enabled in staging", "realm/temp_breakthrough", 0, set("environment_scope", []any{"staging"})},
		{"switch without enabled flag", "realm/temp_breakthrough", 0, del("enabled")},
		{"switch boundary node not a realm boundary", "realm/temp_breakthrough", 0, set("from_node_ids", []any{int64(3)})},
		{"switch boundary node out of range", "realm/temp_breakthrough", 0, set("from_node_ids", []any{int64(24)})},
		{"switch without full cultivation requirement", "realm/temp_breakthrough", 0, set("requires_full_cultivation", false)},

		// settings.
		{"setting scope unknown", "ux/settings", 0, set("scope", "GUILD")},
		{"setting value type unknown", "ux/settings", 0, set("value_type", "FLOAT")},
		{"bool setting with string default", "ux/settings", 0, set("default", "yes")},
		{"quality setting with unknown quality", "ux/settings", 1, set("default", "legend")},
		{"int setting without range", "ux/settings", 2, del("range_lo", "range_hi")},
		{"enum setting without values", "ux/settings", 3, del("enum_values")},
		{"setting without placeholder flag", "ux/settings", 0, del("default_is_placeholder")},
		{"setting key differs from id", "ux/settings", 0, set("setting_name", "other_key")},

		// landmarks, portals, hazard zones.
		{"landmark without map", "world/landmarks", 0, del("map_id")},
		{"landmark discover radius off grid", "world/landmarks", 0, set("discover_radius_m", yamlx.Decimal("3.3"))},
		{"landmark waystone flag missing", "world/landmarks", 0, del("is_waystone")},
		{"landmark marker uppercase", "world/landmarks", 0, set("marker_id", "WAY_A")},
		{"portal without gate marker", "world/portals", 0, del("gate_marker_id")},
		{"portal without arrival point", "world/portals", 0, del("arrival_point_id")},
		{"portal without destination", "world/portals", 0, del("destination_map_id")},
		{"portal blocked state unknown", "world/portals", 0, set("blocked_states", []any{"SLEEPING"})},
		{"hazard kind unknown", "world/hazard_zones", 0, set("kind", "FIRE_WALL")},
		{"hazard without effect", "world/hazard_zones", 0, del("apply_effect_id")},
		{"hazard target unknown", "world/hazard_zones", 0, set("applies_to", []any{"PET"})},
		{"hazard target empty", "world/hazard_zones", 0, set("applies_to", []any{})},
	}
	for _, c := range bad {
		if is := rowCaseAt(t, reg, c.table, c.row, c.mut); len(is) == 0 {
			t.Errorf("%s accepted", c.name)
		}
	}
}

func TestP2S02AcceptsVariants(t *testing.T) {
	reg := repoRegistry(t)
	ok := []rowEdit{
		{"material with larger stack", "item/item_templates", 2, set("stack_limit_count", int64(999))},
		{"unbound tradable material", "item/item_templates", 2, set("tradable", true)},
		{"consumable mana potion", "item/item_templates", 0, set("use_kind", "RECOVER_MP")},
		{"offer unlimited", "npc/offers", 0, both(set("limit", nil), set("reset", nil), del("limit_scope"))},
		{"offer weekly reset", "npc/offers", 0, set("reset", "BUSINESS_WEEK")},
		{"recall success cooldown unset (ISS-196)", "npc/recall_rules", 0, set("success_cooldown_ms_ref", nil)},
		{"switch off in production", "realm/temp_breakthrough", 0, both(set("enabled", false), set("environment_scope", []any{"dev", "test", "staging", "production"}))},
		{"setting without a world marker", "quest/tutorial_steps", 1, del("world_marker_ids")},
		{"forced step shows the loot list", "quest/tutorial_steps", 0, set("hud_elements", []any{"self", "loot"})},
		{"forced step shows chat and the exp bar", "quest/tutorial_steps", 0, set("hud_elements", []any{"self", "chat", "exp"})},
	}
	for _, c := range ok {
		if is := rowCaseAt(t, reg, c.table, c.row, c.mut); len(is) != 0 {
			t.Errorf("%s rejected:\n%s", c.name, issuesText(is))
		}
	}
}

// objective rows in the example: one per kind, in this order (06_data/04§9.1).
var p2s02ObjectiveKinds = []string{"KILL", "INTERACT", "COLLECT", "VISIT", "ESCORT", "DEFEND", "CRAFT", "TRADE", "CHOICE", "MECHANIC"}

// kindFields are the fields only that kind may carry.
var p2s02KindOnly = map[string][]string{
	"KILL":     {"monster_ids", "requires_reward_eligibility"},
	"INTERACT": {"map_id", "interact_marker_id"},
	"COLLECT":  {"item_id"},
	"VISIT":    {"region_id", "landmark_id"},
	"ESCORT":   {"npc_id", "checkpoint_count"},
	"DEFEND":   {"npc_id", "duration_ms"},
	"CRAFT":    {"recipe_id"},
	"TRADE":    {"trade_mode"},
	"CHOICE":   {"options"},
	"MECHANIC": {"mechanic_event_id"},
}

func TestP2S02ObjectiveKindsAreADiscriminatedUnion(t *testing.T) {
	reg := repoRegistry(t)
	_, doc := exampleFor(t, "quest/objectives")
	rows := doc.(map[string]any)["rows"].([]any)
	if len(rows) != len(p2s02ObjectiveKinds) {
		t.Fatalf("example has %d rows, want one per kind (%d)", len(rows), len(p2s02ObjectiveKinds))
	}
	for i, kind := range p2s02ObjectiveKinds {
		row := rows[i].(map[string]any)
		if row["event_type"] != kind {
			t.Fatalf("row %d is %v, want %s", i, row["event_type"], kind)
		}
		// Every own field is required.
		for _, f := range p2s02KindOnly[kind] {
			if f == "landmark_id" || f == "region_id" {
				continue // VISIT takes exactly one of the two
			}
			if is := rowCaseAt(t, reg, "quest/objectives", i, del(f)); len(is) == 0 {
				t.Errorf("%s objective without %s accepted", kind, f)
			}
		}
		// A field of another kind is refused.
		for other, fields := range p2s02KindOnly {
			if other == kind {
				continue
			}
			for _, f := range fields {
				if slices.Contains(p2s02KindOnly[kind], f) {
					continue // npc_id belongs to two kinds
				}
				mut := set(f, sampleFor(f))
				if is := rowCaseAt(t, reg, "quest/objectives", i, mut); len(is) == 0 {
					t.Errorf("%s objective with the %s field %s accepted", kind, other, f)
				}
			}
		}
		// Shared fields.
		for name, mut := range map[string]func(map[string]any){
			"count zero":           set("count", int64(0)),
			"order zero":           set("order", int64(0)),
			"share rule unknown":   set("share_rule", "EVERYONE"),
			"without share rule":   del("share_rule"),
			"event type lowercase": set("event_type", "kill"),
		} {
			if is := rowCaseAt(t, reg, "quest/objectives", i, mut); len(is) == 0 {
				t.Errorf("%s objective, %s, accepted", kind, name)
			}
		}
	}
	// VISIT names exactly one of region and landmark.
	visit := 3
	if is := rowCaseAt(t, reg, "quest/objectives", visit, set("region_id", "qingqiu")); len(is) == 0 {
		t.Error("VISIT naming both a landmark and a region accepted")
	}
	if is := rowCaseAt(t, reg, "quest/objectives", visit, del("landmark_id")); len(is) == 0 {
		t.Error("VISIT naming neither accepted")
	}
	if is := rowCaseAt(t, reg, "quest/objectives", visit, both(del("landmark_id"), set("region_id", "qingqiu"))); len(is) != 0 {
		t.Errorf("VISIT naming a region rejected:\n%s", issuesText(is))
	}
	// A kill objective counts only kills that earn reward eligibility (14 §5).
	if is := rowCaseAt(t, reg, "quest/objectives", 0, set("requires_reward_eligibility", false)); len(is) == 0 {
		t.Error("kill objective that ignores reward eligibility accepted")
	}
	// A choice offers at least one option and says whether each changes the outcome (14 §13).
	// One is enough since P2-D19: the faction view (P2-B19) and confirm-only screens have a single 点头示意.
	if is := rowCaseAt(t, reg, "quest/objectives", 8, func(r map[string]any) { r["options"] = r["options"].([]any)[:1] }); len(is) != 0 {
		t.Errorf("choice with one option rejected:\n%s", issuesText(is))
	}
	if is := rowCaseAt(t, reg, "quest/objectives", 8, func(r map[string]any) { r["options"] = []any{} }); len(is) == 0 {
		t.Error("choice with no option accepted")
	}
	if is := rowCaseAt(t, reg, "quest/objectives", 8, func(r map[string]any) {
		delete(r["options"].([]any)[0].(map[string]any), "affects_outcome")
	}); len(is) == 0 {
		t.Error("choice option without an outcome note accepted")
	}
}

func sampleFor(field string) any {
	switch field {
	case "monster_ids":
		return []any{"sample_a"}
	case "checkpoint_count":
		return int64(1)
	case "duration_ms":
		return int64(1000)
	case "options":
		return []any{map[string]any{"option_id": "a", "text_key": "loc.sample.a", "affects_outcome": false}, map[string]any{"option_id": "b", "text_key": "loc.sample.b", "affects_outcome": false}}
	case "trade_mode":
		return "VIEW_MARKET"
	}
	return "sample_a"
}

// The map source gains slow_zones (P2-S02): a circle or polygon plus the
// hazard_id naming its effect row in world/hazard_zones.
func TestP2S02MapSourceSlowZones(t *testing.T) {
	reg := repoRegistry(t)
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "maps", "test_s05_square", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	base := string(src)
	cases := []struct {
		name, zone string
		ok         bool
	}{
		{"circle", "{id: sz_a, hazard_id: hz_deep_marsh, circle: {x_m: 5, y_m: 5, radius_m: 2}}", true},
		{"polygon", "{id: sz_a, hazard_id: hz_deep_marsh, polygon: [[1, 1], [4, 1], [4, 4]]}", true},
		{"without hazard", "{id: sz_a, circle: {x_m: 5, y_m: 5, radius_m: 2}}", false},
		{"hazard uppercase", "{id: sz_a, hazard_id: HZ, circle: {x_m: 5, y_m: 5, radius_m: 2}}", false},
		{"no shape", "{id: sz_a, hazard_id: hz_deep_marsh}", false},
		{"both shapes", "{id: sz_a, hazard_id: hz_deep_marsh, circle: {x_m: 5, y_m: 5, radius_m: 2}, polygon: [[1, 1], [4, 1], [4, 4]]}", false},
		{"unknown key", "{id: sz_a, hazard_id: hz_deep_marsh, circle: {x_m: 5, y_m: 5, radius_m: 2}, slow_bps: 3000}", false},
	}
	for _, c := range cases {
		doc, err := yamlx.Parse([]byte(base + "slow_zones:\n  - " + c.zone + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		is := reg.ValidateDocument(MapDocument, "m/map.yaml", doc)
		if (len(is) == 0) != c.ok {
			t.Errorf("%s: valid=%v, want %v:\n%s", c.name, len(is) == 0, c.ok, issuesText(is))
		}
	}
}

func TestP2S02ReviewedTablesCoverPhaseFields(t *testing.T) {
	// The tables the task only reviews already carry what phase 2 needs
	// (status dictionary, effects, manual nodes, capacity, currencies).
	reg := repoRegistry(t)
	want := map[string][]string{
		"skill/status":            {"category", "stack_rule", "dispel_level", "end_rules", "death_map_change", "dr_group", "max_stacks"},
		"skill/effects":           {"effect_kind", "status_id", "duration_ms", "tick_interval_ms", "max_hp_ratio_bps", "coefficient_fp"},
		"skill/manuals":           {"passive_nodes", "switch_rule", "shallow_skill_id", "finisher_skill_id"},
		"account/inventory_rules": {"bag", "character_warehouse", "account_warehouse", "ground_ttl_ms_ref", "buyback_list_cap_ref", "buyback_ttl_ref", "buyback_overflow_policy"},
		"eco/currencies":          {"currency_id", "scope", "tradable", "sources", "sinks"},
	}
	for table, fields := range want {
		tb, ok := reg.Table(table)
		if !ok {
			t.Errorf("no table %s", table)
			continue
		}
		for _, f := range fields {
			if !tb.HasColumn(f) {
				t.Errorf("%s has no field %s", table, f)
			}
		}
	}
}
