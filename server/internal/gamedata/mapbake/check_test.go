package mapbake

import (
	"encoding/json"
	"strings"
	"testing"
)

// DEC-2026-111①: probe segments come from the map source; blocked is
// computed by the baker.
func TestProbeSegmentsFromSource(t *testing.T) {
	src := baseMap + `probe_segments:
  - {name: through_wall, a: [28, 15], b: [42, 15]}
  - {name: clear_south, a: [28, 5], b: [42, 5]}
`
	res, err := Bake([]byte(src), Rules{})
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Segments []struct {
			Name    string   `json:"name"`
			A       [2]int64 `json:"a_mm"`
			B       [2]int64 `json:"b_mm"`
			Blocked bool     `json:"blocked"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(res.Probes, &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Segments) != 2 {
		t.Fatalf("%d probe segments, want 2 from the source", len(p.Segments))
	}
	s0, s1 := p.Segments[0], p.Segments[1]
	if s0.Name != "through_wall" || s0.A != [2]int64{28000, 15000} || s0.B != [2]int64{42000, 15000} || !s0.Blocked {
		t.Errorf("segment 0 %+v", s0)
	}
	if s1.Name != "clear_south" || s1.Blocked {
		t.Errorf("segment 1 %+v", s1)
	}
}

func TestProbeSegmentNamesUnique(t *testing.T) {
	src := baseMap + `probe_segments:
  - {name: twice, a: [28, 15], b: [42, 15]}
  - {name: twice, a: [28, 5], b: [42, 5]}
`
	if is := Check(mustParse(t, src), Rules{}); !hasIssue(is, CheckProbe, "twice") {
		t.Fatalf("want MAP-PROBE on twice, got %v", is)
	}
}

// P1-D02 test-first list: geometry, points, reachability and distance rules.
// baseMap is a 60 m square that passes every check with distance rules on;
// each case edits one line of it.
const baseMap = `map_id: fixture_d02
format_version: 1
navmesh_version: 1
sources: [docs/tasks/P1/D.md P1-D02]
size_m: {x_m: 60, y_m: 60}
camera_zones:
  - {id: cz_arena, circle: {x_m: 50, y_m: 50, radius_m: 4}, zoom: 0.75}
  - {id: cz_east, polygon: [[44, 0], [60, 0], [60, 8], [44, 8]], zoom: 0.6}
blockers:
  - {id: blk_wall, polygon: [[30, 10], [40, 10], [40, 20], [30, 20]]}
safe_zones:
  - {id: safe_camp, polygon: [[2, 2], [12, 2], [12, 12], [2, 12]], projectile_rule: VOID_ON_ENTER, summon_rule: VOID_ON_ENTER, enter_exit_notice_key: loc.a}
  - {id: safe_shrine, circle: {x_m: 55, y_m: 5, radius_m: 2}, projectile_rule: VOID_ON_ENTER, summon_rule: VOID_ON_ENTER, enter_exit_notice_key: loc.b}
spawn_points:
  - {id: spawn_main, x_m: 6, y_m: 6, radius_m: 1, rotation_deg: 0}
respawn_points:
  - {id: respawn_camp, x_m: 8, y_m: 4, radius_m: 1, rotation_deg: 90}
spawn_circles:
  - {id: pool_a, x_m: 40, y_m: 40, radius_m: 3}
  - {id: pool_off, x_m: 35, y_m: 15, radius_m: 3, enabled: false}
routes:
  - {id: route_main, route_type: MAIN_LOOP, points: [[12, 14], [20, 14], [20, 40], [36, 40]]}
  - {id: route_patrol, route_type: PATROL, points: [[29, 22], [41, 22]]}
markers:
  - {id: extract_n, marker_type: EXTRACTION, x_m: 30, y_m: 55, radius_m: 1.5}
`

var onRules = Rules{Distance: true, SpawnSafeGapMM: 18000, BlockerLoopGapMM: 4000,
	CampToPoolWalkMS: 35000, PoolToExtractWalkMS: 55000, WalkSpeedMMPerS: 4500}

func edit(t *testing.T, s, from, to string) string {
	t.Helper()
	if from == "" {
		return s
	}
	if n := strings.Count(s, from); n != 1 {
		t.Fatalf("fixture edit %q matches %d times", from, n)
	}
	return strings.Replace(s, from, to, 1)
}

func mustParse(t *testing.T, src string) *Map {
	t.Helper()
	m, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func hasIssue(is []Issue, check, obj string) bool {
	for _, i := range is {
		if i.Check == check && i.Object == obj {
			return true
		}
	}
	return false
}

// A dev-only spawn circle (the dev training spot, user play-test request)
// carries dev_only into the product; circles without it have no dev_only
// key (existing hashes stay). ISS-304 (controller ruling 2026-12-14): the
// dev circle keeps the camp gap rule like every other circle.
func TestDevOnlySpawnCircle(t *testing.T) {
	near := edit(t, baseMap, "  - {id: pool_off,", "  - {id: pool_train, x_m: 20, y_m: 7, radius_m: 2, dev_only: true}\n  - {id: pool_off,")
	if is := Check(mustParse(t, near), onRules); !hasIssue(is, CheckSpawnSafe, "pool_train") {
		t.Fatalf("dev-only circle near the camp not flagged: %v", is)
	}
	formal := edit(t, near, "radius_m: 2, dev_only: true}", "radius_m: 2}")
	if is := Check(mustParse(t, formal), onRules); !hasIssue(is, CheckSpawnSafe, "pool_train") {
		t.Fatalf("formal circle near the camp not flagged: %v", is)
	}
	res, err := Bake([]byte(near), Rules{})
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Circles []map[string]any `json:"spawn_circles"`
	}
	if err := json.Unmarshal(res.Bake, &p); err != nil {
		t.Fatal(err)
	}
	flags := map[string]any{}
	for _, c := range p.Circles {
		flags[c["id"].(string)] = c["dev_only"]
	}
	if flags["pool_train"] != true || flags["pool_a"] != nil {
		t.Fatalf("dev_only in product: %v", flags)
	}
}

// DEC-2026-131②: a respawn point's optional name_key reaches the product;
// without one the product has no name_key (existing hashes stay).
func TestRespawnNameKeyInProduct(t *testing.T) {
	names := func(src string) []string {
		res, err := Bake([]byte(src), Rules{})
		if err != nil {
			t.Fatal(err)
		}
		var p struct {
			Respawn []map[string]any `json:"respawn_points"`
		}
		if err := json.Unmarshal(res.Bake, &p); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range p.Respawn {
			if k, ok := r["name_key"]; ok {
				out = append(out, k.(string))
			}
		}
		return out
	}
	if got := names(baseMap); len(got) != 0 {
		t.Errorf("no name_key in source, product has %v", got)
	}
	src := edit(t, baseMap, "{id: respawn_camp,", "{id: respawn_camp, name_key: loc.map.fx.respawn_camp,")
	if got := names(src); len(got) != 1 || got[0] != "loc.map.fx.respawn_camp" {
		t.Errorf("product name keys %v, want [loc.map.fx.respawn_camp]", got)
	}
}

// A marker's optional art_id (landmark art resource ID) reaches the product
// as art_id; markers without one have no art_id key (existing hashes stay).
func TestMarkerArtIDInProduct(t *testing.T) {
	arts := func(src string) map[string]any {
		res, err := Bake([]byte(src), Rules{})
		if err != nil {
			t.Fatal(err)
		}
		var p struct {
			Markers []map[string]any `json:"markers"`
		}
		if err := json.Unmarshal(res.Bake, &p); err != nil {
			t.Fatal(err)
		}
		out := map[string]any{}
		for _, m := range p.Markers {
			if v, ok := m["art_id"]; ok {
				out[m["id"].(string)] = v
			}
		}
		return out
	}
	if got := arts(baseMap); len(got) != 0 {
		t.Errorf("no art_id in source, product has %v", got)
	}
	const art = "ENV_FXSHRINE_DEFAULT_LANDMARK_V001"
	src := baseMap + "  - {id: lm_a, marker_type: LANDMARK, x_m: 50, y_m: 30, radius_m: 2, art_id: " + art + "}\n"
	if got := arts(src); len(got) != 1 || got["lm_a"] != art {
		t.Errorf("product art ids %v, want lm_a → %s", got, art)
	}
}

// DEC-173 v3: a marker's optional facing_deg (NPC facing, integer degrees,
// 0 east, counter-clockwise) reaches the product as facing_deg; markers
// without one have no facing_deg key (existing hashes stay).
func TestMarkerFacingInProduct(t *testing.T) {
	facings := func(src string) map[string]any {
		res, err := Bake([]byte(src), Rules{})
		if err != nil {
			t.Fatal(err)
		}
		var p struct {
			Markers []map[string]any `json:"markers"`
		}
		if err := json.Unmarshal(res.Bake, &p); err != nil {
			t.Fatal(err)
		}
		out := map[string]any{}
		for _, m := range p.Markers {
			if v, ok := m["facing_deg"]; ok {
				out[m["id"].(string)] = v
			}
		}
		return out
	}
	if got := facings(baseMap); len(got) != 0 {
		t.Errorf("no facing_deg in source, product has %v", got)
	}
	src := baseMap + "  - {id: npc_a_stand, marker_type: NPC, x_m: 50, y_m: 30, radius_m: 1, facing_deg: 315}\n" +
		"  - {id: npc_b_stand, marker_type: NPC, x_m: 54, y_m: 30, radius_m: 1, facing_deg: 0}\n"
	got := facings(src)
	if len(got) != 2 || got["npc_a_stand"] != float64(315) || got["npc_b_stand"] != float64(0) {
		t.Errorf("product facings %v, want npc_a_stand → 315, npc_b_stand → 0", got)
	}
}

func TestBaseMapClean(t *testing.T) {
	m := mustParse(t, baseMap)
	if is := Check(m, onRules); len(is) != 0 {
		t.Fatalf("base fixture has issues: %v", is)
	}
	if len(Product(m)) == 0 {
		t.Fatal("empty product")
	}
}

func TestCheckFindings(t *testing.T) {
	const wall = "[[30, 10], [40, 10], [40, 20], [30, 20]]"
	const split = "blockers:\n  - {id: blk_split, polygon: [[0, 30], [60, 30], [60, 32], [0, 32]]}"
	cases := []struct {
		name, from, to string
		rules          Rules
		check, obj     string
	}{
		{"self-intersecting blocker", wall, "[[30, 10], [40, 20], [40, 10], [30, 20]]", onRules, CheckGeometry, "blk_wall"},
		{"vertex outside the map", wall, "[[30, 10], [60.5, 10], [40, 20], [30, 20]]", onRules, CheckGeometry, "blk_wall"},
		{"first vertex repeated", wall, "[[30, 10], [40, 10], [40, 20], [30, 20], [30, 10]]", onRules, CheckGeometry, "blk_wall"},
		{"degenerate polygon", wall, "[[30, 10], [35, 10], [40, 10]]", onRules, CheckGeometry, "blk_wall"},
		{"two vertices", wall, "[[30, 10], [40, 10]]", onRules, CheckGeometry, "blk_wall"},
		{"spawn point in blocker", "spawn_main, x_m: 6, y_m: 6", "spawn_main, x_m: 35, y_m: 15", onRules, CheckPoint, "spawn_main"},
		{"respawn point in blocker", "respawn_camp, x_m: 8, y_m: 4", "respawn_camp, x_m: 35, y_m: 15", onRules, CheckPoint, "respawn_camp"},
		{"pool centre in blocker", "pool_a, x_m: 40, y_m: 40", "pool_a, x_m: 35, y_m: 15", Rules{}, CheckPoint, "pool_a"},
		{"pool centre on blocker edge", "pool_a, x_m: 40, y_m: 40", "pool_a, x_m: 30, y_m: 15", Rules{}, CheckPoint, "pool_a"},
		{"pool unreachable", "blockers:", split, Rules{}, CheckReach, "pool_a"},
		{"pool without path to camp", "blockers:", split, Rules{}, CheckCampPath, "pool_a"},
		{"no camp safe zone", "spawn_main, x_m: 6, y_m: 6", "spawn_main, x_m: 20, y_m: 5", Rules{}, CheckCampPath, "pool_a"},
		{"pool near polygon safe zone", "pool_a, x_m: 40, y_m: 40", "pool_a, x_m: 25, y_m: 25", onRules, CheckSpawnSafe, "pool_a"},
		{"pool near circle safe zone", "x_m: 55, y_m: 5, radius_m: 2", "x_m: 40, y_m: 52, radius_m: 2", onRules, CheckSpawnSafe, "pool_a"},
		{"pool centre inside safe zone", "pool_a, x_m: 40, y_m: 40", "pool_a, x_m: 7, y_m: 7", onRules, CheckSpawnSafe, "pool_a"},
		{"blocker near main loop", wall, "[[23, 10], [33, 10], [33, 20], [23, 20]]", onRules, CheckBlockerLoop, "blk_wall"},
		{"main loop through blocker", "[20, 40], [36, 40]]", "[20, 40], [36, 40], [36, 15]]", onRules, CheckBlockerLoop, "blk_wall"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := mustParse(t, edit(t, baseMap, c.from, c.to))
			is := Check(m, c.rules)
			if !hasIssue(is, c.check, c.obj) {
				t.Fatalf("want %s on %s, got %v", c.check, c.obj, is)
			}
		})
	}
}

func TestRespawnUnreachable(t *testing.T) {
	src := edit(t, baseMap, "blockers:", "blockers:\n  - {id: blk_split, polygon: [[0, 30], [60, 30], [60, 32], [0, 32]]}")
	src = edit(t, src, "respawn_camp, x_m: 8, y_m: 4", "respawn_camp, x_m: 50, y_m: 50")
	if is := Check(mustParse(t, src), Rules{}); !hasIssue(is, CheckReach, "respawn_camp") {
		t.Fatalf("want %s on respawn_camp, got %v", CheckReach, is)
	}
}

// reachIssue finds a CheckReach issue naming both points.
func reachIssue(is []Issue, a, b string) bool {
	for _, i := range is {
		if i.Check == CheckReach && ((i.Object == a && strings.Contains(i.Message, b)) || (i.Object == b && strings.Contains(i.Message, a))) {
			return true
		}
	}
	return false
}

// DEC-2026-111②: every spawn and respawn point reaches every other one, not
// only the first spawn point; a failure names both points.
func TestSpawnAndRespawnPointsPairwise(t *testing.T) {
	split := "blockers:\n  - {id: blk_split, polygon: [[0, 30], [60, 30], [60, 32], [0, 32]]}"
	t.Run("every pair is reported", func(t *testing.T) {
		src := edit(t, baseMap, "blockers:", split)
		src = edit(t, src, "respawn_camp, x_m: 8, y_m: 4", "respawn_camp, x_m: 50, y_m: 50")
		src = edit(t, src, "respawn_points:", "  - {id: spawn_side, x_m: 9, y_m: 9, radius_m: 1, rotation_deg: 0}\nrespawn_points:")
		is := Check(mustParse(t, src), Rules{})
		for _, pair := range [][2]string{{"spawn_main", "respawn_camp"}, {"spawn_side", "respawn_camp"}} {
			if !reachIssue(is, pair[0], pair[1]) {
				t.Errorf("want %s naming %s and %s, got %v", CheckReach, pair[0], pair[1], is)
			}
		}
		if reachIssue(is, "spawn_main", "spawn_side") {
			t.Errorf("spawn_main and spawn_side are connected, got %v", is)
		}
	})
	t.Run("respawn points without a spawn point", func(t *testing.T) {
		src := edit(t, baseMap, "blockers:", split)
		src = edit(t, src, "  - {id: spawn_main, x_m: 6, y_m: 6, radius_m: 1, rotation_deg: 0}\n", "")
		src = edit(t, src, "\nspawn_points:\n", "\nspawn_points: []\n")
		src = edit(t, src, "respawn_points:", "respawn_points:\n  - {id: respawn_north, x_m: 50, y_m: 50, radius_m: 1, rotation_deg: 0}")
		is := Check(mustParse(t, src), Rules{})
		if !reachIssue(is, "respawn_camp", "respawn_north") {
			t.Errorf("want %s naming respawn_camp and respawn_north, got %v", CheckReach, is)
		}
	})
}

func TestDistanceRulesCanBeSwitchedOff(t *testing.T) {
	cases := []struct{ from, to string }{
		{"pool_a, x_m: 40, y_m: 40", "pool_a, x_m: 25, y_m: 25"},
		{"[[30, 10], [40, 10], [40, 20], [30, 20]]", "[[23, 10], [33, 10], [33, 20], [23, 20]]"},
	}
	for _, c := range cases {
		m := mustParse(t, edit(t, baseMap, c.from, c.to))
		if is := Check(m, onRules); len(is) == 0 {
			t.Errorf("%s: distance rule did not fire", c.to)
		}
		if is := Check(m, Rules{}); len(is) != 0 {
			t.Errorf("%s: issues with distance rules off: %v", c.to, is)
		}
	}
}

func TestStandable(t *testing.T) {
	m := mustParse(t, baseMap)
	g := newGeom(m)
	cases := []struct {
		p    Pt
		want bool
	}{
		{pt(29999, 15000), true}, {pt(30000, 15000), false}, {pt(35000, 15000), false},
		{pt(30000, 10000), false}, {pt(0, 0), true}, {pt(60000, 60000), true}, {pt(60001, 1), false}, {pt(-1, 5), false},
	}
	for _, c := range cases {
		if got := g.standable(c.p); got != c.want {
			t.Errorf("standable(%v) = %v, want %v", c.p, got, c.want)
		}
	}
}
