package mapbake

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P1-D15 follow-up (总指挥 2026-12-29): the default test range is real map
// data, data/maps/test_range, typed TEST_RANGE, and it passes every bake
// check with the formal distance rules on (no wholesale test_ exemption).

var repoMaps = filepath.Join("..", "..", "..", "..", "data", "maps")

func TestTestRangeMapPassesFormalRules(t *testing.T) {
	src := readFile(t, filepath.Join(repoMaps, "test_range", "map.yaml"))
	m := mustParse(t, string(src))
	if m.Type != TypeTestRange {
		t.Fatalf("map_type %q, want %q", m.Type, TypeTestRange)
	}
	if is := Check(m, formalRules(t)); len(is) > 0 {
		t.Fatalf("test_range with the formal rules: %v", is)
	}
	res, err := Bake(src, formalRules(t))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		MapID   string `json:"map_id"`
		MapType string `json:"map_type"`
		Size    struct {
			X int64 `json:"x_mm"`
			Y int64 `json:"y_mm"`
		} `json:"size_mm"`
	}
	if err := json.Unmarshal(res.Bake, &p); err != nil {
		t.Fatal(err)
	}
	if p.MapID != "test_range" || p.MapType != TypeTestRange || p.Size.X != m.Size.X || p.Size.Y != m.Size.Y {
		t.Fatalf("bake head %+v, source size %v", p, m.Size)
	}
}

// Maps without map_type bake without the key, so their content hashes stay.
func TestMapTypeAbsentKeepsKeyOut(t *testing.T) {
	entries, err := os.ReadDir(repoMaps)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		file := filepath.Join(repoMaps, e.Name(), "map.yaml")
		if !e.IsDir() || e.Name() == "test_range" {
			continue
		}
		if _, err := os.Stat(file); err != nil {
			continue
		}
		res, err := Bake(readFile(t, file), Rules{Footprints: repoFootprints(t)})
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		var head map[string]any
		if err := json.Unmarshal(res.Bake, &head); err != nil {
			t.Fatal(err)
		}
		if _, ok := head["map_type"]; ok {
			t.Errorf("%s: bake has map_type without one in the source", e.Name())
		}
	}
}

func TestMapTypeRejectsUnknown(t *testing.T) {
	src := string(readFile(t, filepath.Join(repoMaps, "test_range", "map.yaml")))
	if _, err := Parse([]byte(strings.Replace(src, "\nmap_type: TEST_RANGE", "\nmap_type: ARENA", 1))); err == nil {
		t.Fatal("unknown map_type accepted")
	}
}
