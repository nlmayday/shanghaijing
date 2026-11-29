package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P1-D02: shj-mapbake bakes data/maps/<id>/map.yaml into dist/maps/<id>/.

var (
	repoData  = filepath.Join("..", "..", "..", "data")
	sampleDir = filepath.Join(repoData, "maps", "test_s05_square")
)

const badMap = `map_id: fixture_bad
format_version: 1
navmesh_version: 1
sources: [x]
size_m: {x_m: 30, y_m: 30}
blockers:
  - {id: blk_bow, polygon: [[10, 10], [20, 20], [20, 10], [10, 20]]}
safe_zones: []
spawn_points:
  - {id: spawn_main, x_m: 3, y_m: 3, radius_m: 1, rotation_deg: 0}
respawn_points: []
spawn_circles: []
routes: []
`

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture builds a maps directory holding the sample map (with its
// expected files) and optionally extra map sources.
func fixture(t *testing.T, extra map[string]string) (maps, out string) {
	t.Helper()
	root := t.TempDir()
	maps = filepath.Join(root, "maps")
	for _, f := range []string{"map.yaml", "expected.bake.json", "expected.probes.json"} {
		copyFile(t, filepath.Join(sampleDir, f), filepath.Join(maps, "test_s05_square", f))
	}
	for id, src := range extra {
		if err := os.MkdirAll(filepath.Join(maps, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(maps, id, "map.yaml"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return maps, filepath.Join(root, "dist")
}

func bake(t *testing.T, maps, out string, args ...string) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	base := []string{"-maps", maps, "-out", out, "-config", filepath.Join(repoData, "config"), "-schema", filepath.Join(repoData, "schema")}
	code := run(append(base, args...), &buf)
	return code, buf.String()
}

func TestBakesSampleToExpected(t *testing.T) {
	maps, out := fixture(t, nil)
	for round := 0; round < 2; round++ {
		code, msg := bake(t, maps, out)
		if code != 0 {
			t.Fatalf("round %d: exit %d\n%s", round, code, msg)
		}
		for got, want := range map[string]string{"map.bake.json": "expected.bake.json", "map.probes.json": "expected.probes.json"} {
			g, err := os.ReadFile(filepath.Join(out, "test_s05_square", got))
			if err != nil {
				t.Fatal(err)
			}
			w, _ := os.ReadFile(filepath.Join(sampleDir, want))
			if !bytes.Equal(g, w) {
				t.Errorf("round %d: %s differs from %s", round, got, want)
			}
		}
		if _, err := os.Stat(filepath.Join(out, "test_s05_square", "map.debug.svg")); err != nil {
			t.Errorf("round %d: no debug picture: %v", round, err)
		}
	}
}

func TestDistanceRulesOnForTestMapFails(t *testing.T) {
	maps, out := fixture(t, nil)
	code, msg := bake(t, maps, out, "-distance", "on")
	if code == 0 || !strings.Contains(msg, "pool_a") {
		t.Fatalf("exit %d, want failure naming pool_a:\n%s", code, msg)
	}
}

func TestBadMapRejectedWithObjectID(t *testing.T) {
	maps, out := fixture(t, map[string]string{"fixture_bad": badMap})
	code, msg := bake(t, maps, out)
	if code == 0 || !strings.Contains(msg, "blk_bow") {
		t.Fatalf("exit %d, want failure naming blk_bow:\n%s", code, msg)
	}
	if _, err := os.Stat(filepath.Join(out, "fixture_bad", "map.bake.json")); !os.IsNotExist(err) {
		t.Errorf("rejected map still wrote a product: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "test_s05_square", "map.bake.json")); err != nil {
		t.Errorf("good map not baked alongside the bad one: %v", err)
	}
}

func TestSchemaFailureRejected(t *testing.T) {
	src := strings.Replace(badMap, "blk_bow, polygon: [[10, 10], [20, 20], [20, 10], [10, 20]]", "blk_ok, polygon: [[10, 10], [20, 10], [20, 20]]", 1)
	src = strings.Replace(src, "size_m: {x_m: 30, y_m: 30}", "size_m: {x_m: 30, y_m: 30}\ncamera_zoom: 0.5", 1)
	maps, out := fixture(t, map[string]string{"fixture_bad": src})
	code, msg := bake(t, maps, out, "fixture_bad")
	if code == 0 || !strings.Contains(msg, "camera_zoom") {
		t.Fatalf("exit %d, want schema failure on camera_zoom:\n%s", code, msg)
	}
}

// DEC-2026-111①: probe segments come from map.yaml; expected.probes.json is
// a result to compare against, never an input.
func TestProbeSegmentsReadFromSource(t *testing.T) {
	maps, out := fixture(t, nil)
	if err := os.Remove(filepath.Join(maps, "test_s05_square", "expected.probes.json")); err != nil {
		t.Fatal(err)
	}
	if code, msg := bake(t, maps, out, "test_s05_square"); code != 0 {
		t.Fatalf("exit %d\n%s", code, msg)
	}
	g, err := os.ReadFile(filepath.Join(out, "test_s05_square", "map.probes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(g), `"name":`); n != 7 {
		t.Errorf("%d probe segments without expected.probes.json, want 7 from map.yaml", n)
	}
}

// A stale expected probes file must not leak its segments into the output.
func TestExpectedProbesNotAnInput(t *testing.T) {
	maps, out := fixture(t, nil)
	p := filepath.Join(maps, "test_s05_square", "expected.probes.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bytes.ReplaceAll(raw, []byte(`"name":"crosses"`), []byte(`"name":"stale_name"`)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, msg := bake(t, maps, out, "test_s05_square"); code != 0 {
		t.Fatalf("exit %d\n%s", code, msg)
	}
	g, _ := os.ReadFile(filepath.Join(out, "test_s05_square", "map.probes.json"))
	if bytes.Contains(g, []byte("stale_name")) || !bytes.Contains(g, []byte(`"name":"crosses"`)) {
		t.Error("segments were taken from expected.probes.json instead of map.yaml")
	}
}

func TestUsageErrors(t *testing.T) {
	maps, out := fixture(t, nil)
	if code, _ := bake(t, maps, out, "no_such_map"); code == 0 {
		t.Error("unknown map accepted")
	}
	if code, _ := bake(t, maps, out, "-distance", "maybe"); code == 0 {
		t.Error("bad -distance accepted")
	}
}
