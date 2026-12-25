package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// P1-S05 / DEC-2026-107③: configuration names map points and areas by ID;
// data-check resolves them in the map source of the row's map_id and checks
// their kind; world/maps rows agree with their map source.

var repoMaps = filepath.Join("..", "..", "..", "..", "data", "maps")

// mapSet loads a copy of the sample map as fx_square (plus the sample
// itself) from a temporary directory.
func mapSet(t *testing.T, edit func(string) string) *mapsrc.Set {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(repoMaps, "test_s05_square", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	put := func(id, text string) {
		if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id, "map.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("test_s05_square", string(src))
	text := strings.Replace(string(src), "map_id: test_s05_square", "map_id: fx_square", 1)
	if edit != nil {
		text = edit(text)
	}
	put("fx_square", text)
	reg, _, _ := repo(t)
	set, err := mapsrc.Load(reg, dir)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// mapFixture points the world/maps and world/spawn_groups examples at
// fx_square.
func mapFixture(t *testing.T) *fixture {
	f := newFixture(t).use("world/maps", "world/spawn_groups")
	m := f.row("world/maps", 0)
	m["id"], m["map_id"] = "fx_square", "fx_square"
	m["bounds_m"] = map[string]any{"min_x": int64(0), "min_y": int64(0), "max_x": int64(20), "max_y": int64(20)}
	m["respawn_refs"] = []any{"respawn_camp"}
	m["extraction_refs"] = []any{"extract_n"}
	m["navmesh_version"] = int64(1)
	g := f.row("world/spawn_groups", 0)
	g["map_id"], g["points"] = "fx_square", []any{"pool_a"}
	return f
}

// DEC-2026-131②: a respawn point's name_key must be in the text catalog.
func TestMapRespawnNameKeyInTextCatalog(t *testing.T) {
	const key = "loc.map.fx.respawn_camp"
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "{id: respawn_camp,", "{id: respawn_camp, name_key: "+key+",", 1)
	})
	run := func(keys map[string]bool) []Finding {
		f := mapFixture(t)
		ctx := f.context()
		ctx.Maps = set
		ctx.Text = &TextCatalog{Keys: keys, Resources: map[string]bool{}}
		c, _ := Default().Get(ExtraMapRefs)
		return c.Run(ctx)
	}
	mustFail(t, run(map[string]bool{}), ExtraMapRefs, "name_key", key, "respawn_camp")
	for _, fd := range run(map[string]bool{key: true}) {
		if strings.Contains(fd.String(), "name_key") {
			t.Errorf("key present but finding: %s", fd)
		}
	}
}

// A marker's art_id must be in the asset manifest (resource IDs of the text
// catalog); without a catalog nothing is checked.
func TestMapMarkerArtIDInManifest(t *testing.T) {
	const art = "ENV_FXELITE_DEFAULT_LANDMARK_V001"
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "{id: elite_e,", "{id: elite_e, art_id: "+art+",", 1)
	})
	if len(set.Issues) != 0 {
		var b strings.Builder
		for _, is := range set.Issues {
			if strings.Contains(is.String(), "art_id") {
				b.WriteString(is.String() + "\n")
			}
		}
		if b.Len() > 0 {
			t.Fatalf("schema rejects art_id:\n%s", b.String())
		}
	}
	run := func(resources map[string]bool) []Finding {
		f := mapFixture(t)
		ctx := f.context()
		ctx.Maps = set
		ctx.Text = &TextCatalog{Keys: map[string]bool{}, Resources: resources}
		c, _ := Default().Get(ExtraMapRefs)
		return c.Run(ctx)
	}
	mustFail(t, run(map[string]bool{}), ExtraMapRefs, "art_id", art, "elite_e")
	for _, fd := range run(map[string]bool{art: true}) {
		if strings.Contains(fd.String(), "art_id") {
			t.Errorf("resource present but finding: %s", fd)
		}
	}
}

// ISS-274①: world/maps.camp_point_id (optional) names a marker of the map
// lying inside a safe zone (boundary included); safe_camp is the square
// 1–6 m, safe_shrine the circle at (17, 4) r 2.
func TestMapCampPointInSafeZone(t *testing.T) {
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "markers:\n", "markers:\n"+
			"  - {id: camp_in, marker_type: INTERACT, x_m: 3, y_m: 3, radius_m: 1}\n"+
			"  - {id: camp_edge, marker_type: INTERACT, x_m: 17, y_m: 6, radius_m: 1}\n"+
			"  - {id: camp_out, marker_type: INTERACT, x_m: 10, y_m: 14, radius_m: 1}\n", 1)
	})
	run := func(point any) []Finding {
		f := mapFixture(t)
		f.row("world/maps", 0)["camp_point_id"] = point
		if _, issues := f.build(); len(issues) != 0 {
			t.Fatalf("camp_point_id %v rejected by the schema: %v", point, issues)
		}
		return runMaps(f, set, ExtraMapRefs)
	}
	mustPass(t, run("camp_in"))
	mustPass(t, run("camp_edge"))
	mustPass(t, run(nil))
	mustFail(t, run("camp_out"), ExtraMapRefs, "camp_point_id", "camp_out", "safe zone")
	mustFail(t, run("spawn_main"), ExtraMapRefs, "camp_point_id", "spawn_main", "marker")
	mustFail(t, run("no_such"), ExtraMapRefs, "camp_point_id", "no_such")
}

// ISS-279①: world/maps.recall_mode (optional until D05 fills every formal
// map) is CAMP, IN_CITY or FORBIDDEN; CAMP needs camp_point_id
// (CFG-X-MAP-REFS).
func TestMapRecallMode(t *testing.T) {
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "markers:\n", "markers:\n"+
			"  - {id: camp_in, marker_type: INTERACT, x_m: 3, y_m: 3, radius_m: 1}\n", 1)
	})
	run := func(mode, point any) []Finding {
		f := mapFixture(t)
		f.row("world/maps", 0)["recall_mode"] = mode
		f.row("world/maps", 0)["camp_point_id"] = point
		if _, issues := f.build(); len(issues) != 0 {
			t.Fatalf("recall_mode %v rejected by the schema: %v", mode, issues)
		}
		return runMaps(f, set, ExtraMapRefs)
	}
	mustPass(t, run("CAMP", "camp_in"))
	mustPass(t, run("IN_CITY", nil))
	mustPass(t, run("FORBIDDEN", nil))
	mustPass(t, run(nil, nil))
	mustFail(t, run("CAMP", nil), ExtraMapRefs, "recall_mode", "CAMP", "camp_point_id")

	f := mapFixture(t)
	f.row("world/maps", 0)["recall_mode"] = "TOWN"
	if _, issues := f.build(); len(issues) == 0 {
		t.Fatal("schema accepted recall_mode TOWN")
	}
}

func runMaps(f *fixture, set *mapsrc.Set, id string) []Finding {
	f.t.Helper()
	ctx := f.context()
	ctx.Maps = set
	c, ok := Default().Get(id)
	if !ok {
		f.t.Fatalf("%s not registered", id)
	}
	if c.Requires == nil {
		return c.Run(ctx)
	}
	if reason := c.Requires(ctx); reason != "" {
		f.t.Fatalf("%s disabled: %s", id, reason)
	}
	return c.Run(ctx)
}

func TestMapRefsResolve(t *testing.T) {
	fs := runMaps(mapFixture(t), mapSet(t, nil), ExtraMapRefs)
	if len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
}

func TestMapRefsRejected(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(f *fixture)
		edit   func(string) string
		want   []string
	}{
		{"missing respawn point", func(f *fixture) { f.row("world/maps", 0)["respawn_refs"] = []any{"respawn_nowhere"} }, nil,
			[]string{"respawn_nowhere", "not found"}},
		{"blocker used as a respawn point", func(f *fixture) { f.row("world/maps", 0)["respawn_refs"] = []any{"blk_wall"} }, nil,
			[]string{"blk_wall", "blockers", "respawn_points"}},
		{"elite marker used as an extraction point", func(f *fixture) { f.row("world/maps", 0)["extraction_refs"] = []any{"elite_e"} }, nil,
			[]string{"elite_e", "markers/ELITE", "markers/EXTRACTION"}},
		{"spawn point used as a spawn circle", func(f *fixture) { f.row("world/spawn_groups", 0)["points"] = []any{"spawn_main"} }, nil,
			[]string{"spawn_main", "spawn_circles"}},
		{"points without a map", func(f *fixture) { f.row("world/spawn_groups", 0)["map_id"] = nil }, nil,
			[]string{"pool_a", "map_id"}},
		{"map without a source file", func(f *fixture) {
			m := f.row("world/maps", 0)
			m["id"], m["map_id"] = "fx_missing", "fx_missing"
		}, nil, []string{"fx_missing", "data/maps"}},
		{"navmesh version differs", func(f *fixture) { f.row("world/maps", 0)["navmesh_version"] = int64(2) }, nil,
			[]string{"navmesh_version"}},
		{"bounds differ from the map size", func(f *fixture) {
			f.row("world/maps", 0)["bounds_m"].(map[string]any)["max_x"] = int64(30)
		}, nil, []string{"bounds_m"}},
		{"test sample referenced by configuration", func(f *fixture) {
			f.row("world/spawn_groups", 0)["map_id"] = "test_s05_square"
		}, nil, []string{"test_s05_square", "test_"}},
		{"point renamed in the map source", nil, func(s string) string {
			return strings.Replace(s, "id: pool_a", "id: pool_renamed", 1)
		}, []string{"pool_a", "not found"}},
	}
	for _, c := range cases {
		f := mapFixture(t)
		if c.mutate != nil {
			c.mutate(f)
		}
		fs := runMaps(f, mapSet(t, c.edit), ExtraMapRefs)
		t.Run(c.name, func(t *testing.T) { mustFail(t, fs, ExtraMapRefs, c.want...) })
	}
}

func TestMapSourceFindings(t *testing.T) {
	set := mapSet(t, func(s string) string { return strings.Replace(s, "id: pool_a", "id: blk_wall", 1) })
	mustFail(t, runMaps(newFixture(t), set, ExtraMapSource), ExtraMapSource, "blk_wall")
	if fs := runMaps(newFixture(t), mapSet(t, nil), ExtraMapSource); len(fs) != 0 {
		t.Fatalf("clean maps reported:\n%s", findingsText(fs))
	}
}

func TestMapChecksNeedMaps(t *testing.T) {
	rep := mapFixture(t).report()
	for _, id := range []string{ExtraMapSource, ExtraMapRefs} {
		if r := line(rep, id); r.Status != StatusDisabled {
			t.Errorf("%s without map sources: status %q, want %q", id, r.Status, StatusDisabled)
		}
	}
}

// ISS-154: the new-character spawn parameter set names a map and one of its
// player spawn points; data-check resolves both in the map source.

func spawnFixture(t *testing.T, mapID, point string) *fixture {
	f := mapFixture(t)
	f.paramSet("world", "NEW-CHARACTER-SPAWN-V1", map[string]any{
		"new_character_spawn.map_id":         p("_id", mapID),
		"new_character_spawn.spawn_point_id": p("_id", point),
	})
	return f
}

func TestNewCharacterSpawnResolves(t *testing.T) {
	fs := runMaps(spawnFixture(t, "fx_square", "spawn_main"), mapSet(t, nil), ExtraMapRefs)
	if len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
}

func TestNewCharacterSpawnRejected(t *testing.T) {
	cases := []struct {
		name, mapID, point string
		want               []string
	}{
		{"map without a source file", "fx_missing", "spawn_main", []string{"fx_missing", "data/maps"}},
		{"test sample map", "test_s05_square", "spawn_main", []string{"test_s05_square", "test_"}},
		{"point not in the map", "fx_square", "spawn_nowhere", []string{"spawn_nowhere", "not found"}},
		{"respawn point as spawn point", "fx_square", "respawn_camp", []string{"respawn_camp", "respawn_points", "spawn_points"}},
		{"spawn circle as spawn point", "fx_square", "pool_a", []string{"pool_a", "spawn_circles", "spawn_points"}},
	}
	for _, c := range cases {
		fs := runMaps(spawnFixture(t, c.mapID, c.point), mapSet(t, nil), ExtraMapRefs)
		t.Run(c.name, func(t *testing.T) { mustFail(t, fs, ExtraMapRefs, c.want...) })
	}
}

// ISS-321: the optional hub map (discovered by every character from the
// start) must be a map with a source file, not a test sample.
func TestNewCharacterHubMap(t *testing.T) {
	hub := func(id string) *fixture {
		f := mapFixture(t)
		f.paramSet("world", "NEW-CHARACTER-SPAWN-V1", map[string]any{
			"new_character_spawn.map_id":         p("_id", "fx_square"),
			"new_character_spawn.spawn_point_id": p("_id", "spawn_main"),
			"new_character_spawn.hub_map_id":     p("_id", id),
		})
		return f
	}
	if fs := runMaps(hub("fx_square"), mapSet(t, nil), ExtraMapRefs); len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
	mustFail(t, runMaps(hub("fx_missing"), mapSet(t, nil), ExtraMapRefs), ExtraMapRefs, "fx_missing", "hub_map_id")
	mustFail(t, runMaps(hub("test_s05_square"), mapSet(t, nil), ExtraMapRefs), ExtraMapRefs, "test_s05_square", "test_")
}
