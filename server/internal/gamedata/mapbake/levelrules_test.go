package mapbake

import (
	"testing"
)

// P2-D05 test-first: the level-design bake checks of 03_content/10§2.1, §6,
// §7 and 02_requirements/09§3.1 (exit gaps and reach, slow zones, elite and
// boss distances, NPC stands, camp reach of every gameplay marker). levelMap
// passes every check with levelRules; each case edits one line of it.
const levelMap = baseMap + `  - {id: gate_e, marker_type: GATE, x_m: 57, y_m: 30, radius_m: 2}
  - {id: el_1, marker_type: ELITE, x_m: 50, y_m: 50, radius_m: 3}
  - {id: el_2, marker_type: ELITE, x_m: 18, y_m: 52, radius_m: 3}
  - {id: boss_a, marker_type: BOSS_ARENA, x_m: 30, y_m: 40, radius_m: 3}
  - {id: npc_a, marker_type: NPC, x_m: 8, y_m: 9, radius_m: 0.5}
  - {id: npc_b, marker_type: NPC, x_m: 4, y_m: 10, radius_m: 0.5}
  - {id: lm_a, marker_type: LANDMARK, x_m: 20, y_m: 30, radius_m: 1}
slow_zones:
  - {id: dz_a, hazard_id: hz_x, polygon: [[44, 26], [50, 26], [50, 32], [44, 32]]}
`

// levelRules are onRules with the P2-D05 distances scaled to the 60 m
// fixture (the formal values come from WORLD-MAP-RULES-V1).
var levelRules = func() Rules {
	r := onRules
	r.GateSpawnGapMM = 8000
	r.EliteSafeGapMM = 20000
	r.EliteSpacingMM = 30000
	r.NPCSpacingMM = 4000
	return r
}()

// cornerPen walls off the map's south-east corner (x 52–60, y 0–8) with an
// L-shaped blocker against the map edges: anything inside cannot be walked
// to from the camp.
const cornerPen = "  - {id: blk_pen, polygon: [[50, 0], [52, 0], [52, 8], [60, 8], [60, 10], [50, 10]]}\n"

func TestLevelMapPasses(t *testing.T) {
	if is := Check(mustParse(t, levelMap), levelRules); len(is) != 0 {
		t.Fatalf("level fixture has issues: %v", is)
	}
}

func TestLevelRules(t *testing.T) {
	cases := []struct {
		name, from, to string
		check, obj     string
	}{
		// 03_content/10§2.1: exit circle edge ≥ 8 m from spawn circles, elite spots and boss arenas.
		{"gate near spawn circle", "id: gate_e, marker_type: GATE, x_m: 57, y_m: 30", "id: gate_e, marker_type: GATE, x_m: 47, y_m: 40", CheckGateGap, "gate_e"},
		{"gate near elite", "id: gate_e, marker_type: GATE, x_m: 57, y_m: 30", "id: gate_e, marker_type: GATE, x_m: 57, y_m: 46", CheckGateGap, "gate_e"},
		{"gate near boss arena", "id: gate_e, marker_type: GATE, x_m: 57, y_m: 30", "id: gate_e, marker_type: GATE, x_m: 30, y_m: 47", CheckGateGap, "gate_e"},
		// 03_content/10§7 item 9: every exit walkable from the camp.
		{"gate walled off", "  - {id: gate_e, marker_type: GATE, x_m: 57, y_m: 30, radius_m: 2}",
			"  - {id: gate_e, marker_type: GATE, x_m: 57, y_m: 2, radius_m: 1}", CheckCampPath, "gate_e"},
		{"gate in a blocker", "id: gate_e, marker_type: GATE, x_m: 57, y_m: 30", "id: gate_e, marker_type: GATE, x_m: 35, y_m: 15", CheckCampPath, "gate_e"},
		// 03_content/10§3.2, 02_requirements/09§4.2: a slow zone is walkable, not a blocker.
		{"slow zone over a blocker", "polygon: [[44, 26], [50, 26], [50, 32], [44, 32]]", "polygon: [[38, 18], [44, 18], [44, 22], [38, 22]]", CheckSlowZone, "dz_a"},
		{"slow zone inside a blocker", "polygon: [[44, 26], [50, 26], [50, 32], [44, 32]]", "polygon: [[32, 12], [36, 12], [36, 16], [32, 16]]", CheckSlowZone, "dz_a"},
		// 03_content/10§6: a slow zone covers no exit and no landmark.
		{"slow zone over the gate", "polygon: [[44, 26], [50, 26], [50, 32], [44, 32]]", "polygon: [[50, 26], [56, 26], [56, 32], [50, 32]]", CheckSlowZone, "dz_a"},
		{"slow zone over a landmark", "polygon: [[44, 26], [50, 26], [50, 32], [44, 32]]", "polygon: [[16, 26], [20.5, 26], [20.5, 34], [16, 34]]", CheckSlowZone, "dz_a"},
		// 02_requirements/09§3.1, 03_content/10§7 item 7: elites and bosses ≥ 35 m (here 20) from a safe zone edge.
		{"elite near the camp", "id: el_2, marker_type: ELITE, x_m: 18, y_m: 52", "id: el_2, marker_type: ELITE, x_m: 18, y_m: 30", CheckEliteSafe, "el_2"},
		{"boss near the shrine", "id: boss_a, marker_type: BOSS_ARENA, x_m: 30, y_m: 40", "id: boss_a, marker_type: BOSS_ARENA, x_m: 46, y_m: 24", CheckEliteSafe, "boss_a"},
		// 02_requirements/09§3.1: two elite spots ≥ 60 m (here 30) apart.
		{"elites close", "id: el_2, marker_type: ELITE, x_m: 18, y_m: 52", "id: el_2, marker_type: ELITE, x_m: 30, y_m: 52", CheckEliteSpread, "el_2"},
		// 03_content/10§6, §3.6: NPC stands ≥ 4 m apart, never in a blocker.
		{"npcs close", "id: npc_b, marker_type: NPC, x_m: 4, y_m: 10", "id: npc_b, marker_type: NPC, x_m: 8, y_m: 12", CheckNPCStand, "npc_b"},
		{"npc in a blocker", "id: npc_b, marker_type: NPC, x_m: 4, y_m: 10", "id: npc_b, marker_type: NPC, x_m: 35, y_m: 15", CheckNPCStand, "npc_b"},
		// P2-D05: every elite spot and boss arena walkable from the camp.
		{"elite walled off", "id: el_1, marker_type: ELITE, x_m: 50, y_m: 50, radius_m: 3", "id: el_1, marker_type: ELITE, x_m: 57, y_m: 4, radius_m: 1", CheckCampPath, "el_1"},
		{"boss walled off", "id: boss_a, marker_type: BOSS_ARENA, x_m: 30, y_m: 40, radius_m: 3", "id: boss_a, marker_type: BOSS_ARENA, x_m: 55, y_m: 2, radius_m: 1", CheckCampPath, "boss_a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := edit(t, levelMap, c.from, c.to)
			if c.check == CheckCampPath && c.name != "gate in a blocker" {
				src = edit(t, src, "blockers:\n", "blockers:\n"+cornerPen)
			}
			if is := Check(mustParse(t, src), levelRules); !hasIssue(is, c.check, c.obj) {
				t.Fatalf("want %s on %s, got %v", c.check, c.obj, is)
			}
		})
	}
}

// Disabled objects take no part (DEC-2026-111④): a disabled elite next to
// the camp and a disabled gate next to a spawn circle pass.
func TestLevelRulesSkipDisabled(t *testing.T) {
	src := edit(t, levelMap, "id: el_2, marker_type: ELITE, x_m: 18, y_m: 52, radius_m: 3}", "id: el_2, marker_type: ELITE, x_m: 18, y_m: 30, radius_m: 3, enabled: false}")
	src = edit(t, src, "id: gate_e, marker_type: GATE, x_m: 57, y_m: 30, radius_m: 2}", "id: gate_e, marker_type: GATE, x_m: 47, y_m: 40, radius_m: 2, enabled: false}")
	if is := Check(mustParse(t, src), levelRules); len(is) != 0 {
		t.Fatalf("disabled objects checked: %v", is)
	}
}

// 03_content/10§2.1, §7 item 9: both ends of every paired exit exist (an
// enabled GATE marker on each map, a portal back) and lie inside their map.
func TestGatePairs(t *testing.T) {
	a := mustParse(t, edit(t, levelMap, "map_id: fixture_d02", "map_id: map_a"))
	bSrc := edit(t, levelMap, "map_id: fixture_d02", "map_id: map_b")
	b := mustParse(t, edit(t, bSrc, "id: gate_e,", "id: gate_w,"))
	maps := map[string]*Map{"map_a": a, "map_b": b}
	good := []Portal{
		{ID: "p_ab", MapID: "map_a", GateMarkerID: "gate_e", DestMapID: "map_b"},
		{ID: "p_ba", MapID: "map_b", GateMarkerID: "gate_w", DestMapID: "map_a"},
	}
	if is := CheckGatePairs(maps, good); len(is) != 0 {
		t.Fatalf("good pair has issues: %v", is)
	}
	outside := mustParse(t, edit(t, bSrc, "id: gate_e, marker_type: GATE, x_m: 57,", "id: gate_w, marker_type: GATE, x_m: 59,"))
	off := mustParse(t, edit(t, bSrc, "id: gate_e, marker_type: GATE, x_m: 57, y_m: 30, radius_m: 2}",
		"id: gate_w, marker_type: GATE, x_m: 57, y_m: 30, radius_m: 2, enabled: false}"))
	cases := []struct {
		name    string
		portals []Portal
		maps    map[string]*Map
		obj     string
	}{
		{"no way back", good[:1], maps, "p_ab"},
		{"gate missing", []Portal{good[0], {ID: "p_ba", MapID: "map_b", GateMarkerID: "gate_x", DestMapID: "map_a"}}, maps, "p_ba"},
		{"gate not a GATE", []Portal{good[0], {ID: "p_ba", MapID: "map_b", GateMarkerID: "el_1", DestMapID: "map_a"}}, maps, "p_ba"},
		{"map missing", good, map[string]*Map{"map_a": a}, "p_ba"},
		{"gate outside the map", good, map[string]*Map{"map_a": a, "map_b": outside}, "p_ba"},
		{"gate disabled", good, map[string]*Map{"map_a": a, "map_b": off}, "p_ba"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if is := CheckGatePairs(c.maps, c.portals); !hasIssue(is, CheckGatePair, c.obj) {
				t.Fatalf("want %s on %s, got %v", CheckGatePair, c.obj, is)
			}
		})
	}
}

// P2-D05: cave entrances, extraction points and tribulation platforms are
// only recorded this stage: present with a position, enabled: false.
func TestStageInactiveMarkers(t *testing.T) {
	src := edit(t, levelMap, "  - {id: extract_n, marker_type: EXTRACTION, x_m: 30, y_m: 55, radius_m: 1.5}",
		"  - {id: extract_n, marker_type: EXTRACTION, x_m: 30, y_m: 55, radius_m: 1.5, enabled: false}\n"+
			"  - {id: cave_a, marker_type: CAVE_ENTRANCE, x_m: 5, y_m: 50, radius_m: 2, enabled: false}")
	if is := CheckStageInactive(mustParse(t, src), StageInactiveMarkers); len(is) != 0 {
		t.Fatalf("disabled markers flagged: %v", is)
	}
	if is := CheckStageInactive(mustParse(t, levelMap), StageInactiveMarkers); !hasIssue(is, CheckStageOff, "extract_n") {
		t.Fatalf("enabled extraction point not flagged: %v", is)
	}
	on := edit(t, src, "radius_m: 2, enabled: false}", "radius_m: 2}")
	if is := CheckStageInactive(mustParse(t, on), StageInactiveMarkers); !hasIssue(is, CheckStageOff, "cave_a") {
		t.Fatalf("enabled cave entrance not flagged: %v", is)
	}
}

// Without the distance rules (test_ samples) none of the distance checks run.
func TestLevelRulesNeedDistance(t *testing.T) {
	src := edit(t, levelMap, "id: el_2, marker_type: ELITE, x_m: 18, y_m: 52", "id: el_2, marker_type: ELITE, x_m: 18, y_m: 30")
	if is := Check(mustParse(t, src), Rules{}); hasIssue(is, CheckEliteSafe, "el_2") {
		t.Fatalf("distance rule ran with Distance off: %v", is)
	}
}
