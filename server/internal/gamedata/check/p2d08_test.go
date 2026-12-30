package check

import (
	"slices"
	"strings"
	"testing"
)

// P2-D08: configuration check increments and the stage scope list. Each
// check has one deliberately wrong sample that is rejected. Checks that
// already existed before D08 keep their old samples; the map:
//
//	unregistered status      CFG-CHK-001 (x-target skill/status)  TestP2D08StatusUnregistered
//	trigger chain cycle      CFG-X-TRIGGER-CYCLE                  TestTriggerCycle (rules_test.go)
//	NPC service missing      CFG-CHK-010                          TestP2D08NPCServiceMissing
//	bundle without budget    CFG-CHK-015                          TestBundleMissingBudget (d07_test.go)
//	unpaired exit            CFG-X-PORTAL-PAIR (new)              TestP2D08PortalUnpaired
//	objective type not built CFG-X-OBJECTIVE-TYPE (new)           TestP2D08ObjectiveType*
//
// The real data side of the stage scope (every in-scope skill with a windup
// has a warning asset) is `make data-check` itself, which loads the list.

func TestP2D08StatusUnregistered(t *testing.T) {
	f := newFixture(t).use("skill/effects", "skill/status")
	f.row("skill/effects", 0)["status_id"] = "status_nowhere"
	mustFail(t, f.run("CFG-CHK-001"), "CFG-CHK-001", "status_nowhere", "skill/status", "/status_id")
}

func TestP2D08NPCServiceMissing(t *testing.T) {
	f := newFixture(t).use("npc/npcs", "npc/shops")
	f.row("npc/npcs", 0)["service_ids"] = []any{"svc_nowhere"}
	mustFail(t, f.run("CFG-CHK-010"), "CFG-CHK-010", "svc_nowhere", "/service_ids")
}

// ---- unpaired exit ----

func pairFixture(t *testing.T) *fixture {
	f := newFixture(t).use("world/portals")
	p := f.row("world/portals", 0)
	p["map_id"], p["destination_map_id"] = "map_a", "map_b"
	back := deep(p).(map[string]any)
	back["id"], back["portal_id"] = "portal_back", "portal_back"
	back["map_id"], back["destination_map_id"] = "map_b", "map_a"
	f.setRows("world/portals", []map[string]any{p, back})
	return f
}

func TestP2D08PortalPaired(t *testing.T) {
	mustPass(t, pairFixture(t).run(ExtraPortalPair))
}

func TestP2D08PortalUnpaired(t *testing.T) {
	f := pairFixture(t)
	f.setRows("world/portals", f.rows("world/portals")[:1]) // map_b has no way back
	mustFail(t, f.run(ExtraPortalPair), ExtraPortalPair, "world/portals", "map_a", "map_b", "no exit")
}

// ---- quest objective type not implemented this phase ----

func objTypeContext(t *testing.T, eventType string) *Context {
	f := newFixture(t).use("quest/objectives", "quest/quests")
	q := f.row("quest/quests", 0)
	q["objective_ids"] = []any{"obj_kill"}
	f.setRows("quest/quests", []map[string]any{q})
	objByID(f, "obj_kill")["event_type"] = eventType
	ctx := f.context()
	ctx.Scope = &Scope{Stage: "PX", Quests: []string{rowIDOf(q)}, ObjectiveTypes: []string{"KILL", "INTERACT"}}
	return ctx
}

func runExtra(ctx *Context, id string) []Finding {
	c, _ := Default().Get(id)
	return c.Run(ctx)
}

func TestP2D08ObjectiveTypeImplemented(t *testing.T) {
	mustPass(t, runExtra(objTypeContext(t, "KILL"), ExtraObjectiveType))
}

func TestP2D08ObjectiveTypeNotImplementedRejected(t *testing.T) {
	mustFail(t, runExtra(objTypeContext(t, "CRAFT"), ExtraObjectiveType), ExtraObjectiveType, "obj_kill", "CRAFT", "KILL")
}

func TestP2D08ObjectiveTypeOutsideScopeQuestIgnored(t *testing.T) {
	ctx := objTypeContext(t, "CRAFT")
	ctx.Scope.Quests = []string{"some_other_quest"}
	mustPass(t, runExtra(ctx, ExtraObjectiveType))
}

func TestP2D08ObjectiveTypeNeedsTheScopeList(t *testing.T) {
	ctx := objTypeContext(t, "KILL")
	ctx.Scope.ObjectiveTypes = nil
	c, _ := Default().Get(ExtraObjectiveType)
	if c.Requires == nil || c.Requires(ctx) == "" {
		t.Fatal("a scope list without objective_types must disable the check with a reason, not pass it")
	}
}

// ---- main quest red line, source quality cap ----

func bundleFixture(t *testing.T) (*fixture, map[string]any, map[string]any) {
	f := newFixture(t).use("quest/reward_bundles", "quest/quests")
	q := f.row("quest/quests", 0)
	q["type"] = "MAIN"
	b := f.row("quest/reward_bundles", 0)
	q["reward_bundle_id"] = rowIDOf(b)
	b["equipment_grants"] = []any{map[string]any{
		"slot_id": "weapon", "class_rule": "CLASS_WEAPON", "binding": "CHARACTER", "first_only": true,
		"tutorial_gen": map[string]any{"node": int64(1), "quality_id": "ling", "aptitude_bps": int64(10000), "affix_count": int64(1), "affix_tier": int64(1)},
	}}
	b["entitlements"] = []any{}
	return f, q, b
}

func setGenQuality(b map[string]any, q string) {
	b["equipment_grants"].([]any)[0].(map[string]any)["tutorial_gen"].(map[string]any)["quality_id"] = q
}

func TestP2D08MainRedLinePasses(t *testing.T) {
	f, _, _ := bundleFixture(t)
	mustPass(t, f.run(ExtraMainRedLine))
}

func TestP2D08MainQuestNeverYieldsShenEquipment(t *testing.T) {
	f, _, b := bundleFixture(t)
	setGenQuality(b, "shen")
	mustFail(t, f.run(ExtraMainRedLine), ExtraMainRedLine, "quest/reward_bundles", rowIDOf(b), "shen")
}

func TestP2D08MainQuestNeverYieldsXianOrShenSoul(t *testing.T) {
	for kind, ref := range map[string]string{"NATAL_SOUL": "NATAL_SOUL_XIAN_CHOICE", "SOUL_FRAGMENT": "SOUL_FRAGMENT_SHEN_X1"} {
		f, _, b := bundleFixture(t)
		b["entitlements"] = []any{map[string]any{"entitlement_kind": kind, "entitlement_ref": ref}}
		mustFail(t, f.run(ExtraMainRedLine), ExtraMainRedLine, rowIDOf(b), ref)
	}
}

func TestP2D08MainRedLineIgnoresSideQuests(t *testing.T) {
	f, q, b := bundleFixture(t)
	q["type"] = "SIDE"
	setGenQuality(b, "shen")
	mustPass(t, f.run(ExtraMainRedLine))
}

func TestP2D08QuestSourceCapsEquipmentAtBao(t *testing.T) {
	f, q, b := bundleFixture(t)
	q["type"] = "SIDE"
	setGenQuality(b, "bao")
	mustPass(t, f.run(ExtraSourceQuality))
	setGenQuality(b, "xian")
	mustFail(t, f.run(ExtraSourceQuality), ExtraSourceQuality, "quest/reward_bundles", rowIDOf(b), "xian", "bao")
}

func TestP2D08ShopSourceSellsNoEquipment(t *testing.T) {
	f := newFixture(t).use("npc/offers", "item/equipment_templates")
	mustPass(t, f.run(ExtraSourceQuality))
	eq := rowIDOf(f.row("item/equipment_templates", 0))
	f.row("npc/offers", 0)["item_id"] = eq
	mustFail(t, f.run(ExtraSourceQuality), ExtraSourceQuality, "npc/offers", eq, "equipment")
}

// ---- stage scope list: P2 ----

func TestP2D08RepositoryScopeIsP2(t *testing.T) {
	s, err := LoadScope(repoSchema)
	if err != nil || s == nil {
		t.Fatalf("stage scope list: %v", err)
	}
	if s.Stage != "P2" {
		t.Fatalf("stage %q, want P2", s.Stage)
	}
	for _, ty := range []string{"KILL", "INTERACT", "VISIT", "MECHANIC", "CHOICE", "COLLECT"} {
		if !slices.Contains(s.ObjectiveTypes, ty) {
			t.Errorf("objective_types lacks %s", ty)
		}
	}
	main := 0
	for _, q := range s.Quests {
		if len(q) > 2 && q[:2] == "mq" {
			main++
		}
	}
	if main != 6 {
		t.Errorf("%d main quests in scope, want 6", main)
	}
}

// The list carries the stage's planned counts. A difference to what the list
// really holds is a warning naming both numbers: never silence, never a
// reason to bend the data.
func TestP2D08ScopeTargetsDifferenceWarns(t *testing.T) {
	f, s := scopeFixture(t)
	s.StageTargets = map[string]int64{"class_skills": 32}
	fs := runScope(f, &s, ExtraStageScope)
	mustPass(t, fs)
	mustWarn(t, fs, ExtraStageScope, "class_skills", "32", "1")
	s.StageTargets = map[string]int64{"class_skills": 1}
	for _, fd := range runScope(f, &s, ExtraStageScope) {
		if fd.Check == ExtraStageScope {
			t.Fatalf("matching counts must not report: %s", fd)
		}
	}
}

// Class skills and monster skills are counted apart (总指挥 2026-12-30): the
// plan names one number for each, and the old joint "skills" key is gone.
func TestP2D08ScopeTargetsSplitSkills(t *testing.T) {
	f, s := scopeFixture(t)
	s.StageTargets = map[string]int64{"class_skills": 1, "monster_skills": 0}
	for _, fd := range runScope(f, &s, ExtraStageScope) {
		if fd.Check == ExtraStageScope {
			t.Fatalf("one class skill, no monster skill must match: %s", fd)
		}
	}
	s.StageTargets = map[string]int64{"class_skills": 32, "monster_skills": 1}
	fs := runScope(f, &s, ExtraStageScope)
	mustWarn(t, fs, ExtraStageScope, "class_skills", "32", "1")
	mustWarn(t, fs, ExtraStageScope, "monster_skills", "1", "0")
}

// A preview map (总指挥 2026-12-30, ISS-398③: w03 runs on the dev host but
// is outside the stage plan) stays in the list for bake and resource checks,
// but its map and its NPCs are not counted. service_npcs counts NPCs on a
// counted map that offer at least one service.
func TestScopePreviewMapNotCounted(t *testing.T) {
	f, s := scopeFixture(t)
	f.use("npc/npcs")
	base := f.row("npc/npcs", 0)
	mk := func(id, mapID string, svcs ...any) map[string]any {
		r := map[string]any{}
		for k, v := range base {
			r[k] = v
		}
		r["id"], r["npc_id"], r["map_id"], r["service_ids"] = id, id, mapID, svcs
		return r
	}
	f.setRows("npc/npcs", []map[string]any{
		mk("n_plan_svc", "m_plan", "svc_a"),
		mk("n_plan_none", "m_plan"),
		mk("n_prev_svc", "m_prev", "svc_b"),
	})
	h := strings.Repeat("a", 64)
	s.Maps = []ScopeMap{{ID: "m_plan", NavmeshVersion: 1, BakeContentHash: h}, {ID: "m_prev", NavmeshVersion: 1, BakeContentHash: h, Preview: true}}
	s.StageTargets = map[string]int64{"maps": 1, "service_npcs": 1}
	for _, fd := range runScope(f, &s, ExtraStageScope) {
		if fd.Check == ExtraStageScope && strings.Contains(fd.String(), "stage_targets") {
			t.Fatalf("one counted map and one counted service NPC must match: %s", fd)
		}
	}
	s.StageTargets = map[string]int64{"maps": 2, "service_npcs": 3}
	fs := runScope(f, &s, ExtraStageScope)
	mustWarn(t, fs, ExtraStageScope, "stage_targets.maps", "2", "1")
	mustWarn(t, fs, ExtraStageScope, "stage_targets.service_npcs", "3", "1")
}

// ---- telegraph exemption (ISS-303) ----

// phantomFixture: a monster skill with a windup, no hit shape, no damage, no
// control and no warning asset (the W01 phantom's kind).
func phantomFixture(t *testing.T) *fixture {
	f := splitFixture(t, true, "NONE", 600, nil, nil)
	f.use("skill/effects", "skill/status")
	r := f.row("skill/skills", 0)
	r["coefficient_fp"], r["flat_value"], r["apply_effect_ids"] = int64(0), int64(0), []any{}
	r["vfx_cue"], r["cast_cue"] = "fx_phantom_spawn", nil
	return f
}

func skillID(f *fixture) string { return rowID(f.context().Snap.TableRows("skill/skills")[0]) }

func TestP2D08TelegraphExemptionPasses(t *testing.T) {
	mustPass(t, phantomFixture(t).run(ExtraSkillTelegraph))
}

func TestP2D08TelegraphExemptionNeedsSpawnPresentation(t *testing.T) {
	f := phantomFixture(t)
	f.row("skill/skills", 0)["vfx_cue"] = nil
	mustFail(t, f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, skillID(f), "spawn presentation")
}

func TestP2D08TelegraphExemptionRefusedWithDamage(t *testing.T) {
	f := phantomFixture(t)
	f.row("skill/skills", 0)["coefficient_fp"] = int64(8000)
	mustFail(t, f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, skillID(f), "telegraph_asset")
}

func TestP2D08TelegraphExemptionRefusedWithControl(t *testing.T) {
	f := phantomFixture(t)
	st := f.row("skill/status", 0)
	st["category"] = "HARD_CC"
	ef := f.row("skill/effects", 0)
	ef["effect_kind"], ef["status_id"] = "TAG", rowIDOf(st)
	f.row("skill/skills", 0)["apply_effect_ids"] = []any{rowIDOf(ef)}
	mustFail(t, f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, skillID(f), "telegraph_asset")
}

func TestP2D08TelegraphExemptionDoesNotCoverHeavySkills(t *testing.T) {
	f := phantomFixture(t)
	f.row("skill/skills", 0)["tags"] = []any{"feel.hit_heavy"}
	mustFail(t, f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, skillID(f), "heavy")
}

// In scope the old VFX_… spelling is no longer a warning: the stage needs
// fx_telegraph_* on every skill with a windup (DEC-2026-145, 153①).
func TestP2D08LegacyTelegraphBlocksInScope(t *testing.T) {
	f := telegraphFixture(t, "CIRCLE", 2.5, nil, nil, nil, "VFX_QMJQ2_TELEGRAPH_GROUND_V001")
	id := skillID(f)
	mustFail(t, runTelegraph(scopedTelegraphContext(f, id)), ExtraSkillTelegraph, id, "VFX_QMJQ2_TELEGRAPH_GROUND_V001")
	mustWarn(t, runTelegraph(scopedTelegraphContext(f, "other")), ExtraSkillTelegraph, "VFX_QMJQ2_TELEGRAPH_GROUND_V001")
}
