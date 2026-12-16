package mapsrc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P1-S05: map source format, its schema and the sample map with its
// expected bake files (data/maps/README.md).

var (
	repoMaps   = filepath.Join("..", "..", "..", "..", "data", "maps")
	repoSchema = filepath.Join("..", "..", "..", "..", "data", "schema")
)

const sampleID = "test_s05_square"

func registry(t *testing.T) *schema.Registry {
	t.Helper()
	reg, err := schema.Load(repoSchema)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func issuesText(is []schema.Issue) string {
	var b strings.Builder
	for _, i := range is {
		b.WriteString(i.String() + "\n")
	}
	return b.String()
}

func TestRepoMapsLoad(t *testing.T) {
	set, err := Load(registry(t), repoMaps)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Issues) != 0 {
		t.Fatalf("data/maps has problems:\n%s", issuesText(set.Issues))
	}
	m, ok := set.Map(sampleID)
	if !ok {
		t.Fatalf("sample map %s not loaded", sampleID)
	}
	if m.NavmeshVersion != 1 || m.SizeMM != [2]int64{20000, 20000} {
		t.Errorf("sample: navmesh_version %d size %v, want 1 and 20000×20000 mm", m.NavmeshVersion, m.SizeMM)
	}
	for id, want := range map[string]string{
		"blk_wall": "blockers", "blk_rock": "blockers", "safe_camp": "safe_zones", "safe_shrine": "safe_zones",
		"spawn_main": "spawn_points", "respawn_camp": "respawn_points", "pool_a": "spawn_circles",
		"route_main": "routes", "cz_arena": "camera_zones", "extract_n": "markers/EXTRACTION", "elite_e": "markers/ELITE",
	} {
		if got, ok := m.Kind(id); !ok || got != want {
			t.Errorf("%s: kind %q, want %q", id, got, want)
		}
	}
	if _, ok := m.Kind("nope"); ok {
		t.Error("unknown ID has a kind")
	}
}

func readJSONTree(t *testing.T, path string) (map[string]any, []byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := yamlx.Parse(b)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return v.(map[string]any), b
}

// The expected files are what P1-D02's baker must reproduce byte for byte;
// these assertions pin the facts README §7 states about them.
func TestSampleExpectedBake(t *testing.T) {
	set, err := Load(registry(t), repoMaps)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := set.Map(sampleID)
	if !ok {
		t.Fatal("sample not loaded")
	}
	bake, raw := readJSONTree(t, filepath.Join(repoMaps, sampleID, "expected.bake.json"))
	if string(raw) != string(gamedata.CanonicalJSON(bake))+"\n" {
		t.Error("expected.bake.json is not canonical JSON plus one newline")
	}
	if bake["source_hash"] != m.SourceHash {
		t.Errorf("source_hash %v, map.yaml hashes to %s", bake["source_hash"], m.SourceHash)
	}
	body := map[string]any{}
	for k, v := range bake {
		if k != "content_hash" {
			body[k] = v
		}
	}
	if bake["content_hash"] != gamedata.TreeHash(body) {
		t.Error("content_hash does not match the content")
	}
	var b struct {
		CameraZoom json.Number `json:"camera_zoom"`
		Grid       struct {
			CellMM   int      `json:"cell_mm"`
			Cols     int      `json:"cols"`
			Rows     int      `json:"rows"`
			Walkable []string `json:"walkable"`
		} `json:"grid"`
		Blockers []struct {
			ID    string    `json:"id"`
			BBox  []int64   `json:"bbox_mm"`
			Edges [][]int64 `json:"edges_mm"`
		} `json:"blockers"`
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if b.CameraZoom != "1" {
		t.Errorf("camera_zoom %s, want default 1", b.CameraZoom)
	}
	if b.Grid.CellMM != 500 || b.Grid.Cols != 40 || b.Grid.Rows != 40 || len(b.Grid.Walkable) != 40 {
		t.Fatalf("grid %d mm %d×%d with %d rows, want 500 mm 40×40", b.Grid.CellMM, b.Grid.Cols, b.Grid.Rows, len(b.Grid.Walkable))
	}
	blocked := 0
	for _, row := range b.Grid.Walkable {
		blocked += strings.Count(row, "#")
	}
	// blk_wall covers 8×12 cells; blk_rock's centres with x+y ≤ 30 m: 8+7+…+1.
	if blocked != 96+36 {
		t.Errorf("%d blocked cells, want 132", blocked)
	}
	// Cell (c=16, r=8) is the wall's south-west cell; (c=28+3, r=24+4) has its centre on the hypotenuse.
	if b.Grid.Walkable[8][16] != '#' || b.Grid.Walkable[8][15] != '.' || b.Grid.Walkable[28][31] != '#' || b.Grid.Walkable[28][32] != '.' {
		t.Error("grid cells at the wall corner or on the hypotenuse are wrong")
	}
	if len(b.Blockers) != 2 || b.Blockers[1].ID != "blk_rock" {
		t.Fatalf("blockers %+v", b.Blockers)
	}
	// blk_rock is written clockwise; the bake keeps the first vertex and reverses the rest.
	want := [][]int64{{14000, 12000, 18000, 12000}, {18000, 12000, 14000, 16000}, {14000, 16000, 14000, 12000}}
	if !equalEdges(b.Blockers[1].Edges, want) {
		t.Errorf("blk_rock edges %v, want %v", b.Blockers[1].Edges, want)
	}
}

func equalEdges(a, b [][]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func TestSampleExpectedProbes(t *testing.T) {
	set, err := Load(registry(t), repoMaps)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Map(sampleID)
	probes, raw := readJSONTree(t, filepath.Join(repoMaps, sampleID, "expected.probes.json"))
	if string(raw) != string(gamedata.CanonicalJSON(probes))+"\n" {
		t.Error("expected.probes.json is not canonical JSON plus one newline")
	}
	if m == nil || probes["source_hash"] != m.SourceHash {
		t.Error("expected.probes.json source_hash does not match map.yaml")
	}
	var p struct {
		Points []struct {
			Side      string `json:"side"`
			Standable bool   `json:"standable"`
		} `json:"points"`
		Segments []struct {
			Name    string `json:"name"`
			Blocked bool   `json:"blocked"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Points) != 254 {
		t.Errorf("%d probe points, want 254", len(p.Points))
	}
	for _, pt := range p.Points {
		if (pt.Side == "out") != pt.Standable {
			t.Errorf("sample probe %+v: outer probes are standable and inner ones are not on this map", pt)
		}
	}
	want := map[string]bool{"crosses": true, "grazes_corner": true, "runs_along_edge": true, "ends_on_edge": true,
		"clear_west": false, "clear_hypotenuse": false, "crosses_hypotenuse": true}
	if len(p.Segments) != len(want) {
		t.Errorf("%d probe segments, want %d", len(p.Segments), len(want))
	}
	for _, s := range p.Segments {
		if w, ok := want[s.Name]; !ok || w != s.Blocked {
			t.Errorf("segment %s blocked=%v, want %v", s.Name, s.Blocked, w)
		}
	}
}

// writeMap copies the sample's map.yaml into dir/<id>/ with edits applied.
func writeMap(t *testing.T, dir, id string, edit func(string) string) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(repoMaps, sampleID, "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := edit(string(src))
	if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id, "map.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func replace(old, new string) func(string) string {
	return func(s string) string {
		if !strings.Contains(s, old) {
			panic("sample map has no " + old)
		}
		return strings.Replace(s, old, new, 1)
	}
}

func TestBrokenMapsRejected(t *testing.T) {
	reg := registry(t)
	cases := []struct {
		name, dir string
		edit      func(string) string
		want      string
	}{
		{"duplicate id across kinds", sampleID, replace("id: pool_a", "id: blk_wall"), "blk_wall"},
		{"map_id differs from directory", "other_dir", func(s string) string { return s }, "other_dir"},
		{"camera_zoom below 0.6", sampleID, replace("# camera_zoom 故意不写", "camera_zoom: 0.5\n#"), "camera_zoom"},
		{"zone zoom below 0.6", sampleID, replace("zoom: 0.6}", "zoom: 0.55}"), "zoom"},
		{"missing blockers", sampleID, replace("blockers:", "unused_blockers:"), "blockers"},
		{"coordinate finer than a millimetre", sampleID, replace("x_m: 3.5, y_m: 3.5", "x_m: 3.5005, y_m: 3.5"), "x_m"},
		{"negative coordinate", sampleID, replace("[[8, 4],", "[[-8, 4],"), "polygon"},
		{"safe zone with circle and polygon", sampleID, replace("circle: {x_m: 17, y_m: 4, radius_m: 2},",
			"circle: {x_m: 17, y_m: 4, radius_m: 2}, polygon: [[1, 1], [2, 1], [2, 2]],"), "safe_zones"},
		{"route with one point", sampleID, replace("points: [[3.5, 6.5], [3.5, 12], [10, 12], [10, 17]]", "points: [[3.5, 6.5]]"), "points"},
		{"polygon with two vertices", sampleID, replace("[[14, 12], [14, 16], [18, 12]]", "[[14, 12], [14, 16]]"), "polygon"},
		{"unknown marker type", sampleID, replace("marker_type: ELITE", "marker_type: TREASURE"), "marker_type"},
		{"size off the 0.5 m grid", sampleID, replace("size_m: {x_m: 20,", "size_m: {x_m: 20.2,"), "size_m"},
		{"marker art_id not a resource ID", sampleID, replace("{id: elite_e,", "{id: elite_e, art_id: moon_shrine,"), "art_id"},
		{"marker facing_deg 360", sampleID, replace("{id: elite_e,", "{id: elite_e, facing_deg: 360,"), "facing_deg"},
		{"marker facing_deg negative", sampleID, replace("{id: elite_e,", "{id: elite_e, facing_deg: -45,"), "facing_deg"},
		{"marker facing_deg not an integer", sampleID, replace("{id: elite_e,", "{id: elite_e, facing_deg: 22.5,"), "facing_deg"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		writeMap(t, dir, c.dir, c.edit)
		set, err := Load(reg, dir)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !strings.Contains(issuesText(set.Issues), c.want) {
			t.Errorf("%s: no issue mentioning %q; got:\n%s", c.name, c.want, issuesText(set.Issues))
		}
	}
}

// DEC-173 v3: a marker may carry an optional facing_deg (NPC facing), an
// integer 0–359, 0 east and counter-clockwise like rotation_deg and the
// protocol's Direction; new marker types VIEWPOINT, NARRATIVE and EVENT
// record the 03_content/10 viewpoints, narrative and event points.
func TestMarkerFacingAndNewTypesSchema(t *testing.T) {
	for _, edit := range []func(string) string{
		replace("{id: elite_e,", "{id: elite_e, facing_deg: 315,"),
		replace("{id: elite_e,", "{id: elite_e, facing_deg: 0,"),
		replace("marker_type: ELITE", "marker_type: VIEWPOINT"),
		replace("marker_type: ELITE", "marker_type: NARRATIVE"),
		replace("marker_type: ELITE", "marker_type: EVENT"),
	} {
		dir := t.TempDir()
		writeMap(t, dir, sampleID, edit)
		set, err := Load(registry(t), dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Issues) != 0 {
			t.Errorf("valid marker rejected: %s", issuesText(set.Issues))
		}
	}
}

// A marker may carry an optional art_id in resource ID form (landmark art).
func TestMarkerArtIDSchema(t *testing.T) {
	dir := t.TempDir()
	writeMap(t, dir, sampleID, replace("{id: elite_e,", "{id: elite_e, art_id: ENV_FXELITE_DEFAULT_LANDMARK_V001,"))
	set, err := Load(registry(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range set.Issues {
		if strings.Contains(is.String(), "art_id") {
			t.Errorf("valid art_id rejected: %s", is)
		}
	}
	m, _ := set.Map(sampleID)
	got := m.MarkerArtIDs()
	if len(got) != 1 || got[0].ID != "elite_e" || got[0].Key != "ENV_FXELITE_DEFAULT_LANDMARK_V001" || got[0].Path != "/markers/1/art_id" {
		t.Errorf("marker art ids %+v", got)
	}
}

// DEC-2026-149: the optional ground layer. A valid layer loads; an unknown
// material, a path without a positive width and a stray key are schema issues.
func TestGroundLayerSchema(t *testing.T) {
	reg := registry(t)
	withGround := func(ground string) func(string) string {
		return replace("blockers:", ground+"blockers:")
	}
	const ok = `ground:
  default: grass
  areas:
    - {material: stone, polygon: [[1, 1], [5, 1], [5, 5], [1, 5]]}
  paths:
    - {material: dirt, width_m: 3, points: [[2, 2], [10, 10]]}
`
	good := t.TempDir()
	writeMap(t, good, sampleID, withGround(ok))
	set, err := Load(reg, good)
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range set.Issues {
		if strings.Contains(is.String(), "ground") {
			t.Errorf("valid ground layer rejected: %s", is)
		}
	}
	cases := []struct {
		name, ground, want string
	}{
		{"unknown default material", "ground: {default: lava}\n", "ground"},
		{"unknown area material", "ground:\n  areas:\n    - {material: lava, polygon: [[1, 1], [5, 1], [5, 5]]}\n", "material"},
		{"unknown path material", "ground:\n  paths:\n    - {material: sand, width_m: 3, points: [[1, 1], [5, 5]]}\n", "material"},
		{"zero path width", "ground:\n  paths:\n    - {material: dirt, width_m: 0, points: [[1, 1], [5, 5]]}\n", "width_m"},
		{"path without width", "ground:\n  paths:\n    - {material: dirt, points: [[1, 1], [5, 5]]}\n", "width_m"},
		{"path with one point", "ground:\n  paths:\n    - {material: dirt, width_m: 3, points: [[1, 1]]}\n", "points"},
		{"area with two vertices", "ground:\n  areas:\n    - {material: stone, polygon: [[1, 1], [5, 1]]}\n", "polygon"},
		{"unknown ground key", "ground: {default: grass, water_level: 3}\n", "water_level"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		writeMap(t, dir, sampleID, withGround(c.ground))
		set, err := Load(reg, dir)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !strings.Contains(issuesText(set.Issues), c.want) {
			t.Errorf("%s: no issue mentioning %q; got:\n%s", c.name, c.want, issuesText(set.Issues))
		}
	}
}

func TestStaleExpectedBakeRejected(t *testing.T) {
	dir := t.TempDir()
	writeMap(t, dir, sampleID, replace("radius_m: 2.5", "radius_m: 3"))
	for _, f := range []string{"expected.bake.json", "expected.probes.json"} {
		b, err := os.ReadFile(filepath.Join(repoMaps, sampleID, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, sampleID, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set, err := Load(registry(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	text := issuesText(set.Issues)
	if !strings.Contains(text, "expected.bake.json") || !strings.Contains(text, "expected.probes.json") {
		t.Errorf("stale expected files not reported:\n%s", text)
	}
}

func TestCleanCopyLoads(t *testing.T) {
	dir := t.TempDir()
	writeMap(t, dir, "fx_square", replace("map_id: test_s05_square", "map_id: fx_square"))
	set, err := Load(registry(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Issues) != 0 {
		t.Fatalf("clean copy rejected:\n%s", issuesText(set.Issues))
	}
	if _, ok := set.Map("fx_square"); !ok {
		t.Fatal("fx_square not loaded")
	}
}
