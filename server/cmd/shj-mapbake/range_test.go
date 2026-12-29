package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P1-D15 follow-up (总指挥 2026-12-29): -distance auto switches the
// distance rules off for test_ sample maps by their prefix; a map typed
// TEST_RANGE is a real map and keeps them, whatever its ID.
func TestDistanceRulesOnForTestRangeType(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(sampleDir, "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(b), "map_id: test_s05_square", "map_id: test_rng_fx\nmap_type: TEST_RANGE", 1)
	maps, out := fixture(t, map[string]string{"test_rng_fx": src})
	code, msg := bake(t, maps, out, "test_rng_fx")
	if code == 0 || !strings.Contains(msg, "pool_a") {
		t.Fatalf("exit %d, want the distance rules to reject pool_a:\n%s", code, msg)
	}
	if code, msg := bake(t, maps, out, "test_s05_square"); code != 0 {
		t.Fatalf("sample map without a type must keep the rules off: exit %d\n%s", code, msg)
	}
}

// The repository's test range bakes with every rule, map_id without a
// suffix and its type in the product.
func TestRepositoryTestRangeBakes(t *testing.T) {
	root := t.TempDir()
	maps := filepath.Join(root, "maps")
	copyFile(t, filepath.Join(repoData, "maps", "test_range", "map.yaml"), filepath.Join(maps, "test_range", "map.yaml"))
	copyFile(t, filepath.Join(repoData, "maps", "prop_footprints.yaml"), filepath.Join(maps, "prop_footprints.yaml"))
	code, msg := bake(t, maps, filepath.Join(root, "dist"), "test_range")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, msg)
	}
	got, err := os.ReadFile(filepath.Join(root, "dist", "test_range", "map.bake.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"map_id":"test_range"`, `"map_type":"TEST_RANGE"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("bake product lacks %s", want)
		}
	}
}
