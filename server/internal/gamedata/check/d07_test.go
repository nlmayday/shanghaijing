package check

import (
	"fmt"
	"strings"
	"testing"
)

// P0-D07: the second batch of checks, fixture-driven from the examples of
// the thirteen domains.

func TestSecondBatchRegistered(t *testing.T) {
	rep := newFixture(t).use("realm/realms").report()
	for _, r := range rep.Results {
		if r.Status == StatusUnregistered {
			t.Errorf("%s is %s", r.ID, r.Status)
		}
	}
	if l := line(rep, "CFG-CHK-014"); l.Status != StatusDisabled || l.Reason == "" {
		t.Fatalf("CFG-CHK-014: %+v", l)
	}
}

func TestDomainWithoutDataShowsNoData(t *testing.T) {
	rep := newFixture(t).use("realm/realms").report()
	for _, id := range []string{"CFG-CHK-008", "CFG-CHK-009", "CFG-CHK-010", "CFG-CHK-012", "CFG-CHK-015", "CFG-CHK-018",
		"CFG-CHK-019", "CFG-CHK-022", "CFG-CHK-025", "CFG-CHK-026"} {
		if s := line(rep, id).Status; s != StatusNoData {
			t.Errorf("%s without its domain's data: %s", id, s)
		}
	}
}

// questsFixture: 30 main and 35 side quests, each with its own reward.
func questsFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.gen("quest/quests", "q", 65, func(i int, r map[string]any) {
		r["type"] = "MAIN"
		if i >= 30 {
			r["type"] = "SIDE"
		}
		r["reward_bundle_id"] = fmt.Sprintf("qr%d", i)
		r["prerequisites"] = []any{}
		if i > 0 {
			r["prerequisites"] = []any{fmt.Sprintf("q%d", i-1)}
		}
	})
	f.gen("quest/bounty_template", "bt", 35, nil)
	f.gen("quest/trial_definition", "tr", 4, nil)
	return f
}

func TestQuestsPass(t *testing.T) {
	f := questsFixture(t)
	mustPass(t, f.run("CFG-CHK-008"))
	for _, fd := range f.run("CFG-CHK-001") {
		if fd.Blocking && fd.Path == "/prerequisites" {
			t.Fatalf("acyclic quest graph reported: %s", fd)
		}
	}
}

func TestQuestCycle(t *testing.T) {
	f := questsFixture(t)
	f.row("quest/quests", 0)["prerequisites"] = []any{"q5"}
	mustFail(t, f.run("CFG-CHK-001"), "CFG-CHK-001", "cycle", "q0")
}

func TestQuestMainCount(t *testing.T) {
	f := questsFixture(t)
	f.row("quest/quests", 29)["type"] = "SIDE"
	mustFail(t, f.run("CFG-CHK-008"), "CFG-CHK-008", "main_quests", "29")
}

func TestQuestSharedReward(t *testing.T) {
	f := questsFixture(t)
	f.row("quest/quests", 7)["reward_bundle_id"] = "qr3"
	mustFail(t, f.run("CFG-CHK-008"), "CFG-CHK-008", "qr3", "q7")
}

func worldFixture(t *testing.T) *fixture {
	return newFixture(t).use("world/maps", "world/spawn_groups", "world/instance_rules")
}

// Points come from the map sources (DEC-2026-107③); maps_test.go builds a
// fixture pointing world/maps and world/spawn_groups at the fx_square copy
// of the sample map.

func TestWorldPointsPass(t *testing.T) {
	mustPass(t, worldFixture(t).run("CFG-CHK-009"))
	mustPass(t, runMaps(mapFixture(t), mapSet(t, nil), "CFG-CHK-009"))
}

// ISS-300③: the neutral hub is no realm region; the five-region count of
// CFG-CHK-009 leaves it out.
func TestWorldRegionCountLeavesOutHub(t *testing.T) {
	regions := func(n int) *fixture {
		f := newFixture(t).use("world/regions")
		hub := deep(f.row("world/regions", 1)).(map[string]any)
		f.gen("world/regions", "r", n, nil)
		f.setRows("world/regions", append(f.rows("world/regions"), hub))
		return f
	}
	for _, f := range regions(5).run("CFG-CHK-009") {
		if strings.Contains(f.String(), "regions:") {
			t.Errorf("five regions and the hub: %s", f)
		}
	}
	mustFail(t, regions(4).run("CFG-CHK-009"), "CFG-CHK-009", "regions: 4")
}

func TestWorldPointOutsideBounds(t *testing.T) {
	set := mapSet(t, func(s string) string { return strings.Replace(s, "x_m: 4, y_m: 2,", "x_m: 25, y_m: 2,", 1) })
	mustFail(t, runMaps(mapFixture(t), set, "CFG-CHK-009"), "CFG-CHK-009", "respawn_camp", "bounds")
}

func TestWorldExtractionOverlapsSpawn(t *testing.T) {
	set := mapSet(t, func(s string) string { return strings.Replace(s, "x_m: 10, y_m: 18,", "x_m: 5, y_m: 15,", 1) })
	mustFail(t, runMaps(mapFixture(t), set, "CFG-CHK-009"), "CFG-CHK-009", "extract_n", "pool_a")
}

func npcFixture(t *testing.T) *fixture {
	return newFixture(t).use("npc/offers", "npc/shops", "item/item_templates")
}

func TestOffersPass(t *testing.T) {
	mustPass(t, npcFixture(t).run("CFG-CHK-010"))
}

func TestOfferItemMissing(t *testing.T) {
	f := npcFixture(t)
	f.row("npc/offers", 0)["item_id"] = "nope"
	mustFail(t, f.run("CFG-CHK-010"), "CFG-CHK-010", "nope")
}

func TestOfferLimitWithoutReset(t *testing.T) {
	f := npcFixture(t)
	f.row("npc/offers", 0)["reset"] = nil
	mustFail(t, f.run("CFG-CHK-010"), "CFG-CHK-010", "offer_potion_hp_1", "reset")
}

func TestNPCCount(t *testing.T) {
	f := npcFixture(t)
	f.use("npc/npcs")
	mustFail(t, f.run("CFG-CHK-010"), "CFG-CHK-010", "service_npcs", "1")
}

func textContext(t *testing.T, f *fixture) *Context {
	ctx := f.context()
	ctx.Text = &TextCatalog{Keys: map[string]bool{}, Resources: map[string]bool{}}
	return ctx
}

func TestTextWaitsForCatalog(t *testing.T) {
	rep := newFixture(t).use("skill/skills").report()
	if l := line(rep, "CFG-CHK-011"); l.Status != StatusDisabled || l.Reason == "" {
		t.Fatalf("CFG-CHK-011 without catalogs: %+v", l)
	}
}

func TestTextKeysAndResources(t *testing.T) {
	f := newFixture(t).use("skill/skills")
	f.setRows("skill/skills", f.rows("skill/skills")[:1])
	ctx := textContext(t, f)
	sk := f.row("skill/skills", 0)
	tb, _ := ctx.Schemas.Table("skill/skills")
	ctx.Text.Keys[sk["display_name_key"].(string)] = true
	for _, v := range tb.TypedValues(sk, "key") {
		ctx.Text.Keys[v.Value] = true
	}
	for _, v := range tb.TypedValues(sk, "resource_id") {
		ctx.Text.Resources[v.Value] = true
	}
	mustPass(t, checkText(ctx))
	if fs := checkText(ctx); len(fs) != 0 {
		t.Fatalf("complete catalogs still report:\n%s", findingsText(fs))
	}

	delete(ctx.Text.Keys, sk["risk_text_key"].(string))
	mustFail(t, checkText(ctx), "CFG-CHK-011", "risk_text_key")

	ctx.Text.Keys[sk["risk_text_key"].(string)] = true
	delete(ctx.Text.Resources, sk["icon_id"].(string))
	fs := checkText(ctx)
	mustPass(t, fs) // a decorative icon only warns
	if len(fs) != 1 {
		t.Fatalf("missing icon: want one warning, got:\n%s", findingsText(fs))
	}
}

func TestSKUPass(t *testing.T) {
	mustPass(t, newFixture(t).use("commerce/sku").run("CFG-CHK-012"))
}

func TestSKUMissingParts(t *testing.T) {
	cases := map[string]any{"region": []any{}, "refund": nil, "price": map[string]any{"US": int64(1)}}
	for field, v := range cases {
		f := newFixture(t).use("commerce/sku")
		f.row("commerce/sku", 0)[field] = v
		mustFail(t, f.run("CFG-CHK-012"), "CFG-CHK-012", field)
	}
}

func TestBundlesPass(t *testing.T) {
	mustPass(t, newFixture(t).use("quest/reward_bundles").run("CFG-CHK-015"))
}

func TestBundleMissingBudget(t *testing.T) {
	f := newFixture(t).use("quest/reward_bundles")
	f.row("quest/reward_bundles", 0)["budget_id"] = nil
	mustFail(t, f.run("CFG-CHK-015"), "CFG-CHK-015", "qr_mq101", "budget_id")

	f = newFixture(t).use("quest/reward_bundles")
	f.row("quest/reward_bundles", 0)["quest_sub_budget_id"] = nil
	mustFail(t, f.run("CFG-CHK-015"), "CFG-CHK-015", "quest_sub_budget_id")

	f = newFixture(t).use("quest/reward_bundles")
	f.row("quest/reward_bundles", 0)["expected_claim_rate"] = nil
	mustFail(t, f.run("CFG-CHK-015"), "CFG-CHK-015", "expected_claim_rate")
}

func TestBundleTribulationVectorNotZero(t *testing.T) {
	f := newFixture(t).use("quest/reward_bundles")
	f.row("quest/reward_bundles", 1)["budget_vector"].(map[string]any)["spirit_stone"] = int64(5)
	mustFail(t, f.run("CFG-CHK-015"), "CFG-CHK-015", "qr_djq101", "spirit_stone")
}

func TestTypedRequiredFields(t *testing.T) {
	f := newFixture(t).use("social/guild_warehouse_rules", "social/ranger_contracts")
	mustPass(t, f.run("CFG-CHK-017"))

	f.row("social/guild_warehouse_rules", 0)["publicity_ms"] = int64(1000) // P1 row
	delete(f.row("social/guild_warehouse_rules", 1), "publicity_ms")       // P3 row
	fs := f.run("CFG-CHK-017")
	mustFail(t, fs, "CFG-CHK-017", "gw_p1", "publicity_ms", "P3")
	mustFail(t, fs, "CFG-CHK-017", "gw_p3", "publicity_ms")

	f = newFixture(t).use("social/ranger_contracts")
	f.row("social/ranger_contracts", 0)["no_choice_of_side"] = true // RED_HUNT row
	mustFail(t, f.run("CFG-CHK-017"), "CFG-CHK-017", "ranger_red_hunt", "no_choice_of_side")
}

func TestStateMachineRefResolves(t *testing.T) {
	f := newFixture(t).use("social/ranger_contracts")
	f.row("social/ranger_contracts", 0)["state_machine_ref"] = "TECH-DOMAIN-001§99.9"
	mustFail(t, f.run("CFG-CHK-017"), "CFG-CHK-017", "§99.9")
}

func TestPaidContentPass(t *testing.T) {
	mustPass(t, newFixture(t).use("commerce/sku", "commerce/public_blessing", "commerce/monthly_pass").run("CFG-CHK-018"))
}

func TestPaidContentForbiddenFields(t *testing.T) {
	cases := []struct{ table, field string }{
		{"commerce/public_blessing", "drop_rate_bps"},
		{"commerce/sku", "spirit_stone_amount"},
		{"commerce/monthly_pass", "damage_bonus_fp"},
		{"commerce/monthly_pass", "kill_cultivation_bonus_fp"},
	}
	for _, c := range cases {
		f := newFixture(t).use(c.table)
		f.row(c.table, 0)[c.field] = int64(1)
		mustFail(t, f.run("CFG-CHK-018"), "CFG-CHK-018", c.field)
	}
	f := newFixture(t).use("commerce/monthly_pass")
	f.row("commerce/monthly_pass", 0)["cultivation_bonus"].(map[string]any)["budget_id"] = "CULT-KILL"
	mustFail(t, f.run("CFG-CHK-018"), "CFG-CHK-018", "CULT-PASS")
}

func TestAntiCheat(t *testing.T) {
	f := newFixture(t).use("govern/anti_cheat_rules")
	mustPass(t, f.run("CFG-CHK-019"))
	r := f.row("govern/anti_cheat_rules", 0)
	r["speed_windows"] = r["speed_windows"].([]any)[:1]
	mustFail(t, f.run("CFG-CHK-019"), "CFG-CHK-019", "speed_windows")

	f = newFixture(t).use("govern/anti_cheat_rules")
	f.row("govern/anti_cheat_rules", 0)["auto_punish"] = true
	mustFail(t, f.run("CFG-CHK-019"), "CFG-CHK-019", "auto_punish")
}

func capacityFixture(t *testing.T, freeMax int64, paidSameAsFree bool) *fixture {
	f := newFixture(t).use("account/inventory_rules", "eco/market_rules")
	p := map[string]any{}
	for _, prefix := range []string{"bag", "warehouse"} {
		p[prefix+".base_slots"] = map[string]any{"type": "_count", "value": int64(40)}
		p[prefix+".breakthrough_bonus_slots"] = map[string]any{"type": "_count", "value": int64(5)}
		p[prefix+".breakthrough_nodes"] = map[string]any{"type": "_count", "value": []any{int64(4), int64(8), int64(12), int64(16)}}
		p[prefix+".free_max"] = map[string]any{"type": "_count", "value": freeMax}
		p[prefix+".paid_extension"] = map[string]any{"type": "_count", "value": int64(40)}
	}
	for _, k := range []string{"account_warehouse.base_slots", "account_warehouse.paid_extension", "ground_ttl.equipment_and_soul",
		"ground_ttl.material", "buyback_list_cap", "buyback_ttl"} {
		p[k] = map[string]any{"type": "_count", "value": int64(1)}
	}
	f.paramSet("account", "ACCOUNT-INVENTORY-RULES-V1", p)
	f.paramSet("eco", "ECO-MARKET-RULES-V1", map[string]any{
		"listing_cap.base":               map[string]any{"type": "_count", "value": int64(10)},
		"listing_cap.breakthrough_bonus": map[string]any{"type": "_count", "value": int64(5)},
		"listing_cap.pass_bonus":         map[string]any{"type": "_count", "value": int64(5)},
		"listing_cap.max":                map[string]any{"type": "_count", "value": int64(20)},
	})
	if paidSameAsFree {
		f.row("account/inventory_rules", 0)["bag"].(map[string]any)["paid_extension_ref"] = "param:ACCOUNT-INVENTORY-RULES-V1/bag.free_max"
	}
	return f
}

func TestCapacityPass(t *testing.T) {
	mustPass(t, capacityFixture(t, 60, false).run("CFG-CHK-022"))
}

func TestCapacityOverlap(t *testing.T) {
	mustFail(t, capacityFixture(t, 50, false).run("CFG-CHK-022"), "CFG-CHK-022", "free_max")
	mustFail(t, capacityFixture(t, 60, true).run("CFG-CHK-022"), "CFG-CHK-022", "paid_extension_ref")
}

func TestListingCapOverMax(t *testing.T) {
	f := capacityFixture(t, 60, false)
	f.params["eco/params/ECO-MARKET-RULES-V1.yaml"]["params"].(map[string]any)["listing_cap.max"] = map[string]any{"type": "_count", "value": int64(15)}
	mustFail(t, f.run("CFG-CHK-022"), "CFG-CHK-022", "listing_cap")
}

func TestSpawnAndInstanceRules(t *testing.T) {
	f := worldFixture(t)
	mustPass(t, f.run("CFG-CHK-025"))
	f.row("world/spawn_groups", 0)["budget_id"] = ""
	f.row("world/spawn_groups", 0)["budget"].(map[string]any)["scale_with_population"] = true
	fs := f.run("CFG-CHK-025")
	mustFail(t, fs, "CFG-CHK-025", "qq_fox_east", "budget_id")
	mustFail(t, fs, "CFG-CHK-025", "scale_with_population")

	f = worldFixture(t)
	delete(f.row("world/instance_rules", 0), "time_limit_ms_ref")
	f.row("world/instance_rules", 1)["on_timeout"] = "EXTRACT_AS_SAFE"
	fs = f.run("CFG-CHK-025")
	mustFail(t, fs, "CFG-CHK-025", "cave_huang_moon", "time_limit_ms_ref")
	mustFail(t, fs, "CFG-CHK-025", "team_boss_xushou", "CLOSE")
}

// The dev training spot (user play-test request): a dev_only pool may only
// apply to dev and test, and training dummies only belong on dev_only
// pools. A formal configuration that would load it fails the check, so the
// server refuses to start (like real-name passthrough and bulk accounts).
func TestDevOnlySpawnPools(t *testing.T) {
	devRow := func(f *fixture) map[string]any {
		r := f.row("world/spawn_groups", 0)
		r["tags"] = []any{"dev_only"}
		r["environment_scope"] = []any{"dev", "test"}
		r["training_dummies"] = map[string]any{"count": int64(2), "hp_max": int64(100000)}
		return r
	}
	f := worldFixture(t)
	devRow(f)
	mustPass(t, f.run("CFG-CHK-025"))

	f = worldFixture(t)
	devRow(f)["environment_scope"] = []any{"dev", "test", "production"}
	mustFail(t, f.run("CFG-CHK-025"), "CFG-CHK-025", "qq_fox_east", "environment_scope")

	f = worldFixture(t)
	devRow(f)["environment_scope"] = []any{}
	mustFail(t, f.run("CFG-CHK-025"), "CFG-CHK-025", "qq_fox_east", "environment_scope")

	f = worldFixture(t)
	devRow(f)["tags"] = []any{}
	mustFail(t, f.run("CFG-CHK-025"), "CFG-CHK-025", "qq_fox_east", "training_dummies")
}

// A pool that is not dev_only must not name a dev_only monster template
// (the dev training spot's high-damage monster): the monster would load in
// staging or production through it.
func TestFormalPoolNamesDevOnlyMonster(t *testing.T) {
	setup := func(poolDevOnly bool) *fixture {
		f := worldFixture(t).use("monster/monster_templates")
		m := f.row("monster/monster_templates", 0)
		m["tags"], m["environment_scope"] = []any{"dev_only"}, []any{"dev", "test"}
		p := f.row("world/spawn_groups", 0)
		p["monster_pool"] = []any{m["id"]}
		if poolDevOnly {
			p["tags"], p["environment_scope"] = []any{"dev_only"}, []any{"dev", "test"}
		}
		return f
	}
	mustFail(t, setup(false).run("CFG-CHK-025"), "CFG-CHK-025", "qq_fox_east", "dev_only monster")
	mustPass(t, setup(true).run("CFG-CHK-025"))
}

// A pool's spawn_node (02_requirements/10 §2: the spawn node is
// configured) lies within [node_lo, node_hi] of every monster it names.
func TestSpawnNodeWithinTemplateRange(t *testing.T) {
	setup := func(node int64) *fixture {
		f := worldFixture(t).use("monster/monster_templates")
		f.row("world/spawn_groups", 0)["spawn_node"] = node // qingqiu_fox_normal: node_lo 1, node_hi 2
		return f
	}
	mustPass(t, setup(2).run("CFG-CHK-025"))
	mustFail(t, setup(3).run("CFG-CHK-025"), "CFG-CHK-025", "qq_fox_east", "spawn_node")
}

func governFixture(t *testing.T, frontline, max int64, reward map[string]any) *fixture {
	f := newFixture(t).use("govern/sanction_limits", "liveops/comp_policy")
	p := map[string]any{"approval_matrix": map[string]any{"type": "_key", "value": "loc.gm.matrix.default"}}
	for _, k := range []string{"auto_risk_restriction_max_ms", "readonly_freeze_max_ms", "suspend_max_ms", "asset_freeze_max_ms"} {
		p[k] = map[string]any{"type": "_ms", "value": int64(86400000)}
	}
	p["mute_frontline_max_ms"] = map[string]any{"type": "_ms", "value": frontline}
	p["mute_max_ms"] = map[string]any{"type": "_ms", "value": max}
	f.paramSet("govern", "GOVERN-SANCTION-LIMITS-V1", p)
	f.paramSet("liveops", "LIVEOPS-COMP-POLICY-V1", map[string]any{
		"unit_reward": map[string]any{"type": "_amount", "value": reward},
		"per_day_cap": map[string]any{"type": "_count", "value": int64(1)},
		"max_days":    map[string]any{"type": "_count", "value": int64(7)},
	})
	return f
}

func TestGovernPass(t *testing.T) {
	reward := map[string]any{"cultivation": int64(100), "spirit_stone": int64(10)}
	mustPass(t, governFixture(t, 3600000, 86400000, reward).run("CFG-CHK-026"))
}

func TestGovernFrontlineAboveMax(t *testing.T) {
	reward := map[string]any{"cultivation": int64(100), "spirit_stone": int64(10)}
	mustFail(t, governFixture(t, 90000000, 86400000, reward).run("CFG-CHK-026"), "CFG-CHK-026", "mute_frontline_max_ms")
}

func TestCompPolicyComponents(t *testing.T) {
	reward := map[string]any{"cultivation": int64(100), "material": int64(3)}
	mustFail(t, governFixture(t, 3600000, 86400000, reward).run("CFG-CHK-026"), "CFG-CHK-026", "material")

	f := governFixture(t, 3600000, 86400000, map[string]any{"cultivation": int64(1)})
	f.row("liveops/comp_policy", 0)["manual_amount"] = true
	mustFail(t, f.run("CFG-CHK-026"), "CFG-CHK-026", "manual_amount")
}

func TestUniqueSourcesTableNotEnteredWarnsInDev(t *testing.T) {
	f := newFixture(t).use("set/unique_items")
	ctx := f.context()
	fs := ctx.uniqueSources()
	mustPass(t, fs)
	if len(fs) != 1 {
		t.Fatalf("want one warning about set/sources, got:\n%s", findingsText(fs))
	}
	ctx.Release = true
	mustFail(t, ctx.uniqueSources(), "CFG-CHK-003", "set/sources")
}
