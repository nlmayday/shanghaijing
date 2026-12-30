package check

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ISS-371 (总指挥 2026-12-28, follow-up to ISS-343/364): a quest objective
// point lies outside the aggro reach of every spawn group that is dangerous
// to the quest's acceptance node N: a monster ranked above the normal ranks,
// or one spawned above N. Point spawns: distance from the objective to the
// spawn circle's edge; patrol spawns: distance to the route polyline. It has
// to exceed aggro_m plus WORLD-MAP-RULES-V1/map_rules.quest_point_aggro_gap_m.
// A monster that is the objective's own target (kill, observe) is exempt.

// aggroMapEdit grows the sample map to 200 m and adds the circles, the
// patrol route and the markers the fixtures use.
func aggroMapEdit(text string) string {
	text = strings.Replace(text, "size_m: {x_m: 20, y_m: 20}", "size_m: {x_m: 200, y_m: 200}", 1)
	text = strings.Replace(text, "spawn_circles:\n", "spawn_circles:\n"+
		"  - {id: sc_danger, x_m: 100, y_m: 100, radius_m: 2}\n", 1)
	text = strings.Replace(text, "routes:\n", "routes:\n"+
		"  - {id: patrol_x, route_type: PATROL, points: [[150, 150], [190, 150]]}\n", 1)
	text = strings.Replace(text, "markers:\n", "markers:\n"+
		// 10 m from the circle centre: 8 m from its edge.
		"  - {id: int_near, marker_type: INTERACT, x_m: 100, y_m: 110, radius_m: 1}\n"+
		// 30 m from the centre: 28 m from its edge.
		"  - {id: int_far, marker_type: INTERACT, x_m: 100, y_m: 130, radius_m: 1}\n"+
		// 5 m south of the patrol line's middle.
		"  - {id: int_patrol, marker_type: INTERACT, x_m: 170, y_m: 145, radius_m: 1}\n"+
		"  - {id: ev_near, marker_type: EVENT, x_m: 100, y_m: 110, radius_m: 1}\n", 1)
	return text
}

// aggroFixture: quest q_aggro (MAIN, required_node 1) with one INTERACT
// objective at marker; spawn group grp_danger draws monster mon_x (rank,
// spawn_node) on sc_danger; aggro_m 8, margin 3 -> the limit is 11 m.
func aggroFixture(t *testing.T, marker, rank string, spawnNode int64) *fixture {
	f := newFixture(t).use("quest/quests", "quest/objectives", "monster/monster_templates", "world/spawn_groups")
	q := f.row("quest/quests", 0)
	q["id"], q["quest_id"], q["type"], q["required_node"] = "q_aggro", "q_aggro", "MAIN", int64(1)
	q["objective_ids"] = []any{"obj_point"}
	obj := deep(f.row("quest/objectives", 1)).(map[string]any) // INTERACT example
	obj["id"], obj["map_id"], obj["interact_marker_id"] = "obj_point", "fx_square", marker
	f.setRows("quest/objectives", []map[string]any{obj})
	mon := deep(f.row("monster/monster_templates", 0)).(map[string]any)
	mon["id"], mon["monster_id"], mon["rank"], mon["aggro_m"], mon["node_lo"], mon["node_hi"] = "mon_x", "mon_x", rank, int64(8), int64(1), int64(1)
	f.setRows("monster/monster_templates", []map[string]any{mon})
	g := f.row("world/spawn_groups", 0)
	g["id"], g["pool_id"], g["map_id"], g["monster_pool"], g["points"] = "grp_danger", "grp_danger", "fx_square", []any{"mon_x"}, []any{"sc_danger"}
	g["spawn_node"] = spawnNode
	f.paramSet("world", "WORLD-MAP-RULES-V1", map[string]any{
		"map_rules.spawn_circle_safe_zone_gap_m":   map[string]any{"type": "_m", "value": int64(18)},
		"map_rules.blocker_main_loop_gap_m":        map[string]any{"type": "_m", "value": int64(4)},
		"map_rules.tutorial_spawn_safe_zone_gap_m": map[string]any{"type": "_m", "value": int64(3)},
		"map_rules.camp_to_pool_walk_max_ms":       map[string]any{"type": "_ms", "value": int64(35000)},
		"map_rules.pool_to_extraction_walk_max_ms": map[string]any{"type": "_ms", "value": int64(55000)},
		"map_rules.quest_point_aggro_gap_m":        map[string]any{"type": "_m", "value": int64(3)},
		"map_rules.quest_point_normal_node_gap":    map[string]any{"type": "_count", "value": int64(2)},
		"map_rules.spawn_band_point_margin_m":      map[string]any{"type": "_m", "value": int64(2)},
		"map_rules.gate_spawn_gap_m":               map[string]any{"type": "_m", "value": int64(8)},
		"map_rules.elite_boss_safe_zone_gap_m":     map[string]any{"type": "_m", "value": int64(35)},
		"map_rules.elite_spacing_m":                map[string]any{"type": "_m", "value": int64(60)},
		"map_rules.npc_spacing_m":                  map[string]any{"type": "_m", "value": int64(4)},
	})
	return f
}

// runAggro runs the check on the fixture without the formal pending list.
func runAggro(t *testing.T, f *fixture) []Finding {
	t.Helper()
	return runAggroPending(t, f, nil)
}

func runAggroPending(t *testing.T, f *fixture, pending []string) []Finding {
	t.Helper()
	ctx := f.context()
	ctx.Maps = mapSet(t, aggroMapEdit)
	ctx.Targets.QuestAggroPending = pending
	c, ok := Default().Get(ExtraQuestAggro)
	if !ok {
		t.Fatalf("%s not registered", ExtraQuestAggro)
	}
	if reason := c.Requires(ctx); reason != "" {
		t.Fatalf("%s disabled: %s", ExtraQuestAggro, reason)
	}
	return c.Run(ctx)
}

func TestQuestAggroElitePointInsideFails(t *testing.T) {
	fs := runAggro(t, aggroFixture(t, "int_near", "ELITE", 1))
	mustFail(t, fs, ExtraQuestAggro, "q_aggro", "obj_point", "int_near", "grp_danger", "sc_danger", "8.0 m", "11.0 m")
}

func TestQuestAggroElitePointOutsidePasses(t *testing.T) {
	fs := runAggro(t, aggroFixture(t, "int_far", "ELITE", 1))
	if len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
}

// The objective's own kill target is exempt: a personal KILL unit whose
// trigger circle sits next to the elite it is meant to fight.
func TestQuestAggroKillTargetExempt(t *testing.T) {
	kill := func(target string) *fixture {
		f := aggroFixture(t, "int_far", "ELITE", 1).use("quest/personal_units")
		o := f.row("quest/objectives", 0)
		delete(o, "map_id")
		delete(o, "interact_marker_id")
		o["event_type"], o["monster_ids"], o["requires_reward_eligibility"] = "KILL", []any{target}, true
		pu := f.row("quest/personal_units", 0)
		pu["map_id"], pu["trigger_marker_id"], pu["trigger_radius_m"] = "fx_square", "ev_near", int64(1)
		pu["objective_event_type"], pu["objective_ref"], pu["monster_id"] = "KILL", target, target
		f.setRows("quest/personal_units", []map[string]any{pu})
		return f
	}
	if fs := runAggro(t, kill("mon_x")); len(fs) != 0 {
		t.Fatalf("kill target not exempt:\n%s", findingsText(fs))
	}
	// Control: the same circle killing something else is inside the elite's reach
	// (8 m to the edge, minus the 1 m trigger radius).
	mustFail(t, runAggro(t, kill("mon_other")), ExtraQuestAggro, "ev_near", "grp_danger", "7.0 m")
}

func TestQuestAggroPatrolRouteFails(t *testing.T) {
	f := aggroFixture(t, "int_patrol", "RARE", 1)
	g := f.row("world/spawn_groups", 0)
	g["points"], g["patrol_route_id"] = []any{}, "patrol_x"
	mustFail(t, runAggro(t, f), ExtraQuestAggro, "int_patrol", "grp_danger", "patrol_x", "5.0 m", "11.0 m")
}

// 总指挥 2026-12-28 (ISS-371 ruling ①): a normal monster counts only when
// it spawns at least map_rules.quest_point_normal_node_gap (2) nodes above
// N; one node above is the ordinary field gradient.
func TestQuestAggroNormalBelowNodeGapIgnored(t *testing.T) {
	for _, rank := range []string{"NORMAL", "NORMAL_MELEE"} {
		for _, node := range []int64{1, 2} {
			if fs := runAggro(t, aggroFixture(t, "int_near", rank, node)); len(fs) != 0 {
				t.Fatalf("%s at spawn_node %d for a node-1 quest:\n%s", rank, node, findingsText(fs))
			}
		}
	}
}

func TestQuestAggroNormalAtNodeGapCounts(t *testing.T) {
	mustFail(t, runAggro(t, aggroFixture(t, "int_near", "NORMAL_MELEE", 3)), ExtraQuestAggro,
		"int_near", "grp_danger", "node 3")
}

// Elite and above count at any node, below N too.
func TestQuestAggroEliteCountsAtAnyNode(t *testing.T) {
	f := aggroFixture(t, "int_near", "ELITE", 1)
	f.row("quest/quests", 0)["required_node"] = int64(5)
	mustFail(t, runAggro(t, f), ExtraQuestAggro, "int_near", "grp_danger", "N=5")
}

// A side quest without required_node takes the highest node its
// prerequisites ask for: a node-3 normal is not dangerous behind a node-2
// main quest, but is behind a node-1 one.
func TestQuestAggroSideQuestInheritsPrerequisiteNode(t *testing.T) {
	side := func(prereqNode int64) *fixture {
		f := aggroFixture(t, "int_near", "NORMAL_MELEE", 3)
		main := deep(f.row("quest/quests", 0)).(map[string]any)
		main["id"], main["quest_id"], main["required_node"], main["objective_ids"] = "q_main", "q_main", prereqNode, []any{}
		q := f.row("quest/quests", 0)
		q["type"], q["required_node"], q["prerequisites"] = "SIDE", nil, []any{"q_main"}
		f.setRows("quest/quests", append(f.rows("quest/quests"), main))
		return f
	}
	if fs := runAggro(t, side(2)); len(fs) != 0 {
		t.Fatalf("node-3 normal behind a node-2 prerequisite:\n%s", findingsText(fs))
	}
	mustFail(t, runAggro(t, side(1)), ExtraQuestAggro, "q_aggro", "int_near", "N=1")
}

func TestQuestAggroNeedsNormalNodeGapParameter(t *testing.T) {
	f := aggroFixture(t, "int_far", "ELITE", 1)
	delete(f.params["world/params/WORLD-MAP-RULES-V1.yaml"]["params"].(map[string]any), "map_rules.quest_point_normal_node_gap")
	mustFail(t, runAggro(t, f), ExtraQuestAggro, "map_rules.quest_point_normal_node_gap")
}

// ISS-371 ruling ②: an exemption names one point and one spawn group and
// carries a reason; it covers only that pair, a blank reason fails, and an
// exemption that covers nothing fails (exemptions stay per point and live).
func exemptFixture(t *testing.T, marker, group, reason string) *fixture {
	f := aggroFixture(t, "int_near", "ELITE", 1)
	f.row("quest/objectives", 0)["aggro_exemptions"] = []any{
		map[string]any{"marker_id": marker, "spawn_group_id": group, "reason": reason}}
	return f
}

func TestQuestAggroExemptionCoversItsPair(t *testing.T) {
	if fs := runAggro(t, exemptFixture(t, "int_near", "grp_danger", "首领场地边缘，任务语义如此")); len(fs) != 0 {
		t.Fatalf("exempted pair still reported:\n%s", findingsText(fs))
	}
	fs := runAggro(t, exemptFixture(t, "int_near", "grp_other", "首领场地边缘，任务语义如此"))
	mustFail(t, fs, ExtraQuestAggro, "int_near", "grp_danger", "8.0 m")
	mustFail(t, fs, ExtraQuestAggro, "grp_other", "covers nothing")
}

func TestQuestAggroExemptionNeedsReason(t *testing.T) {
	mustFail(t, runAggro(t, exemptFixture(t, "int_near", "grp_danger", "   ")), ExtraQuestAggro,
		"obj_point", "aggro_exemptions", "reason")
	f := exemptFixture(t, "int_near", "grp_danger", "x")
	delete(f.row("quest/objectives", 0)["aggro_exemptions"].([]any)[0].(map[string]any), "reason")
	if _, issues := f.build(); len(issues) == 0 {
		t.Fatal("schema accepted an exemption without reason")
	}
}

func TestQuestAggroUnusedExemptionFails(t *testing.T) {
	f := exemptFixture(t, "int_near", "grp_danger", "首领场地边缘，任务语义如此")
	f.row("quest/objectives", 0)["interact_marker_id"] = "int_far"
	mustFail(t, runAggro(t, f), ExtraQuestAggro, "obj_point", "int_near", "grp_danger", "covers nothing")
}

func TestQuestAggroNeedsMarginParameter(t *testing.T) {
	f := aggroFixture(t, "int_far", "ELITE", 1)
	delete(f.params, "world/params/WORLD-MAP-RULES-V1.yaml")
	mustFail(t, runAggro(t, f), ExtraQuestAggro, "map_rules.quest_point_aggro_gap_m")
}

func TestMapRouteIndexed(t *testing.T) {
	set := mapSet(t, aggroMapEdit)
	m, _ := set.Map("fx_square")
	pts, ok := m.Route("patrol_x")
	if !ok || len(pts) != 2 || pts[0] != (geom.Pt{X: 150_000, Y: 150_000}) || pts[1] != (geom.Pt{X: 190_000, Y: 150_000}) {
		t.Fatalf("route patrol_x: %v %v", pts, ok)
	}
	if _, ok := m.Route("no_such_route"); ok {
		t.Fatal("unknown route found")
	}
}

// A pair waiting for the controller's ruling (check_targets
// quest_aggro_pending) only warns; an entry that no longer fails blocks so
// the list only shrinks.
func TestQuestAggroPendingWarnsAndStaleBlocks(t *testing.T) {
	run := func(marker string) []Finding {
		return runAggroPending(t, aggroFixture(t, marker, "ELITE", 1), []string{"q_aggro/obj_point/grp_danger"})
	}
	fs := run("int_near")
	if len(fs) != 1 || fs[0].Blocking || !strings.Contains(fs[0].Message, "pending ruling") {
		t.Fatalf("pending pair should warn once:\n%s", findingsText(fs))
	}
	mustFail(t, run("int_far"), ExtraQuestAggro, "q_aggro/obj_point/grp_danger", "no longer fails")
}
