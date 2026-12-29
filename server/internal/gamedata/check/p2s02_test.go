package check

import (
	"fmt"
	"slices"
	"testing"
)

// P2-S02: cross-table rules for the phase-2 schema increments.

func chain(f *fixture, n int, loopBack bool) {
	rows := make([]map[string]any, n)
	base := f.rows("quest/dialogue_refs")[0]
	for i := range rows {
		r := deep(base).(map[string]any)
		id := fmt.Sprintf("dlg_%d", i)
		r["id"] = id
		r["choices"] = []any{}
		if i+1 < n {
			r["next_dialogue_id"] = fmt.Sprintf("dlg_%d", i+1)
		} else if loopBack {
			r["next_dialogue_id"] = "dlg_0"
		} else {
			r["next_dialogue_id"] = nil
		}
		rows[i] = r
	}
	f.setRows("quest/dialogue_refs", rows)
}

func TestDialogueChainWithinFourScreens(t *testing.T) {
	f := newFixture(t).use("quest/dialogue_refs")
	chain(f, 4, false)
	mustPass(t, f.run(ExtraDialogue))
	f = newFixture(t).use("quest/dialogue_refs")
	chain(f, 5, false)
	mustFail(t, f.run(ExtraDialogue), ExtraDialogue, "dlg_0", "5 screens", "4")
}

func TestDialogueChoiceBranchesCountLongestPath(t *testing.T) {
	f := newFixture(t).use("quest/dialogue_refs")
	chain(f, 5, false)
	rows := f.rows("quest/dialogue_refs")
	// dlg_0 offers a choice that jumps to dlg_2: the longest path from dlg_0 is still 5 screens through dlg_1.
	rows[0]["next_dialogue_id"] = nil
	rows[0]["choices"] = []any{
		map[string]any{"option_id": "a", "text_key": "loc.fx.a", "affects_outcome": false, "next_dialogue_id": "dlg_1"},
		map[string]any{"option_id": "b", "text_key": "loc.fx.b", "affects_outcome": false, "next_dialogue_id": "dlg_4"},
	}
	mustFail(t, f.run(ExtraDialogue), ExtraDialogue, "dlg_0", "5 screens")
}

func TestDialogueCycleRejected(t *testing.T) {
	f := newFixture(t).use("quest/dialogue_refs")
	chain(f, 2, true)
	mustFail(t, f.run(ExtraDialogue), ExtraDialogue, "cycle")
}

func TestTutorialStepsAgreeWithTheirFlow(t *testing.T) {
	f := newFixture(t).use("quest/tutorial_flows", "quest/tutorial_steps")
	mustPass(t, f.run(ExtraTutorial))

	f = newFixture(t).use("quest/tutorial_flows", "quest/tutorial_steps")
	f.row("quest/tutorial_steps", 1)["mode"] = "FORCED"
	mustFail(t, f.run(ExtraTutorial), ExtraTutorial, "tut_compare_step1", "mode")

	f = newFixture(t).use("quest/tutorial_flows", "quest/tutorial_steps")
	extra := deep(f.row("quest/tutorial_steps", 0)).(map[string]any)
	extra["id"] = "tut_forced_dup"
	f.setRows("quest/tutorial_steps", []map[string]any{f.row("quest/tutorial_steps", 0), f.row("quest/tutorial_steps", 1), extra})
	mustFail(t, f.run(ExtraTutorial), ExtraTutorial, "tut_forced_dup", "order 1")

	f = newFixture(t).use("quest/tutorial_flows", "quest/tutorial_steps")
	f.setRows("quest/tutorial_steps", []map[string]any{f.row("quest/tutorial_steps", 1)})
	mustFail(t, f.run(ExtraTutorial), ExtraTutorial, "tut_forced", "no steps")
}

func TestTutorialStepOrdersAreContiguous(t *testing.T) {
	f := newFixture(t).use("quest/tutorial_flows", "quest/tutorial_steps")
	f.row("quest/tutorial_steps", 0)["order"] = int64(3)
	mustFail(t, f.run(ExtraTutorial), ExtraTutorial, "tut_forced", "orders")
}

func TestSettingsDefaultsInsideTheirDomain(t *testing.T) {
	f := newFixture(t).use("ux/settings")
	mustPass(t, f.run(ExtraSettings))

	f = newFixture(t).use("ux/settings")
	f.row("ux/settings", 3)["default"] = "random"
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "target_priority", "enum_values")

	f = newFixture(t).use("ux/settings")
	f.row("ux/settings", 2)["default"] = int64(500)
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "camera_zoom_percent", "range")

	f = newFixture(t).use("ux/settings")
	f.row("ux/settings", 2)["range_lo"] = int64(200)
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "camera_zoom_percent", "range_lo")

	f = newFixture(t).use("ux/settings")
	f.row("ux/settings", 3)["enum_values"] = []any{"nearest", "nearest"}
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "target_priority", "duplicate")
}

func TestSettingNameIsUniqueAcrossScopes(t *testing.T) {
	f := newFixture(t).use("ux/settings")
	dup := deep(f.row("ux/settings", 0)).(map[string]any)
	dup["id"] = "auto_pickup_enabled_2"
	f.setRows("ux/settings", append(f.rows("ux/settings"), dup))
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "auto_pickup_enabled_2", "auto_pickup_enabled")
}

// P2-B16 (15§12.1, FR-SET-001): a never_off setting has no "off" value in
// its domain or default: BOOL defaults true, INT ranges start above 0,
// ENUM has no "off".
func TestNeverOffSettingsHaveNoOffValue(t *testing.T) {
	f := newFixture(t).use("ux/settings")
	for _, i := range []int{0, 2, 3} {
		f.row("ux/settings", i)["never_off"] = true
	}
	mustPass(t, f.run(ExtraSettings))

	f = newFixture(t).use("ux/settings")
	f.row("ux/settings", 0)["never_off"] = true
	f.row("ux/settings", 0)["default"] = false
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "auto_pickup_enabled", "never_off")

	f = newFixture(t).use("ux/settings")
	f.row("ux/settings", 2)["never_off"] = true
	f.row("ux/settings", 2)["range_lo"] = int64(0)
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "camera_zoom_percent", "never_off")

	f = newFixture(t).use("ux/settings")
	f.row("ux/settings", 3)["never_off"] = true
	f.row("ux/settings", 3)["enum_values"] = []any{"nearest", "off"}
	mustFail(t, f.run(ExtraSettings), ExtraSettings, "target_priority", "never_off")
}

func unlockFixture(t *testing.T, ids ...any) *fixture {
	f := newFixture(t).use("realm/realm_nodes", "skill/skills")
	f.setRows("realm/realm_nodes", f.rows("realm/realm_nodes")[:1])
	f.row("realm/realm_nodes", 0)["unlock_ids"] = ids
	return f
}

func TestUnlockIDsAreFromTheVocabularyOrSkills(t *testing.T) {
	_, tg, _ := repo(t)
	for _, want := range []string{"slot.active_1", "slot.active_2", "slot.active_3", "manual.trial", "manual.finisher", "capacity.bag", "capacity.character_warehouse", "map.enter", "shop.npc"} {
		if !slices.Contains(tg.UnlockIDs, want) {
			t.Errorf("unlock vocabulary lacks %s", want)
		}
	}
	skill := rowID(newFixture(t).use("skill/skills").context().Snap.TableRows("skill/skills")[0])
	mustPass(t, unlockFixture(t, skill, "slot.active_1", "manual.trial", "capacity.bag").run(ExtraUnlockIDs))
	mustFail(t, unlockFixture(t, "slot.active_9").run(ExtraUnlockIDs), ExtraUnlockIDs, "slot.active_9")
	mustFail(t, unlockFixture(t, "no_such_skill").run(ExtraUnlockIDs), ExtraUnlockIDs, "no_such_skill")
	mustFail(t, unlockFixture(t, "slot.active_1", "slot.active_1").run(ExtraUnlockIDs), ExtraUnlockIDs, "slot.active_1", "twice")
}

func hazardFixture(t *testing.T, category string, withStatus bool) *fixture {
	f := newFixture(t).use("world/hazard_zones", "skill/effects", "skill/status")
	st := f.row("skill/status", 0)
	st["category"] = category
	ef := f.row("skill/effects", 0)
	if withStatus {
		ef["status_id"] = rowID2(st)
	} else {
		delete(ef, "status_id")
	}
	f.row("world/hazard_zones", 0)["apply_effect_id"] = rowID2(ef)
	return f
}

func rowID2(m map[string]any) string { s, _ := m["id"].(string); return s }

func TestHazardEffectAppliesASlowStatus(t *testing.T) {
	mustPass(t, hazardFixture(t, "SLOW", true).run(ExtraHazard))
	mustFail(t, hazardFixture(t, "HARD_CC", true).run(ExtraHazard), ExtraHazard, "hz_deep_marsh", "SLOW")
	mustFail(t, hazardFixture(t, "SLOW", false).run(ExtraHazard), ExtraHazard, "hz_deep_marsh", "no status")
}

func TestSlowZoneHazardMustBeConfigured(t *testing.T) {
	set := mapSet(t, func(s string) string {
		return s + "slow_zones:\n  - {id: sz_a, hazard_id: hz_missing, circle: {x_m: 5, y_m: 5, radius_m: 2}}\n"
	})
	run := func(hazard string) []Finding {
		f := newFixture(t).use("world/hazard_zones")
		f.row("world/hazard_zones", 0)["id"] = hazard
		ctx := f.context()
		ctx.Maps = set
		c, _ := Default().Get(ExtraHazard)
		return c.Run(ctx)
	}
	mustFail(t, run("hz_deep_marsh"), ExtraHazard, "fx_square", "sz_a", "hz_missing")
	mustPass(t, run("hz_missing"))
}

// portalCtx puts a portal and a transport route against the fx_square map
// source (spawn point spawn_main, gate-less sample).
func portalCtx(t *testing.T, arrival, spawn string) []Finding {
	f := newFixture(t).use("world/portals", "npc/transport")
	p := f.row("world/portals", 0)
	p["map_id"], p["destination_map_id"], p["arrival_point_id"] = "fx_square", "fx_square", arrival
	r := f.row("npc/transport", 0)
	r["destination"], r["spawn_id"] = "fx_square", spawn
	// The second sample route (city → camp) lands on the same map's spawn.
	r1 := f.row("npc/transport", 1)
	r1["destination"], r1["spawn_id"] = "fx_square", "spawn_main"
	ctx := f.context()
	ctx.Maps = mapSet(t, nil)
	c, _ := Default().Get(ExtraPortal)
	return c.Run(ctx)
}

func TestPortalAndRouteArrivalPointsExistInTheDestinationMap(t *testing.T) {
	mustPass(t, portalCtx(t, "spawn_main", "spawn_main"))
	mustFail(t, portalCtx(t, "nowhere", "spawn_main"), ExtraPortal, "portal_qq_to_city", "nowhere")
	mustFail(t, portalCtx(t, "spawn_main", "nowhere"), ExtraPortal, "route_qq_city", "nowhere")
	// A pool circle is not an arrival point.
	mustFail(t, portalCtx(t, "pool_a", "spawn_main"), ExtraPortal, "portal_qq_to_city", "pool_a", "spawn_points")
}

func TestPortalRefusesTheTestSampleMapAsDestination(t *testing.T) {
	f := newFixture(t).use("world/portals")
	f.row("world/portals", 0)["destination_map_id"] = "test_s05_square"
	f.row("world/portals", 0)["arrival_point_id"] = "spawn_main"
	ctx := f.context()
	ctx.Maps = mapSet(t, nil)
	c, _ := Default().Get(ExtraPortal)
	mustFail(t, c.Run(ctx), ExtraPortal, "test_s05_square", "test sample")
}
