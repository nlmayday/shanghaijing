package mapsrc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P2-D18: the prop footprint table data/maps/prop_footprints.yaml sits in
// the map directory root. Load validates it against
// data/schema/maps/prop_footprints.schema.yaml and keeps its bytes for the
// bake check; a directory without it has none.
func TestFootprintTableLoads(t *testing.T) {
	set, err := Load(registry(t), repoMaps)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Footprints) == 0 {
		t.Fatal("data/maps footprint table not loaded")
	}
	dir := t.TempDir()
	writeMap(t, dir, sampleID, func(s string) string { return s })
	if set, err = Load(registry(t), dir); err != nil || set.Footprints != nil || len(set.Issues) != 0 {
		t.Fatalf("directory without a table: %v %v %v", err, set.Footprints, set.Issues)
	}
}

func TestFootprintTableSchema(t *testing.T) {
	reg := registry(t)
	for name, c := range map[string]struct{ src, want string }{
		"unknown shape":     {"format_version: 1\nfootprints:\n  - {art_id: ENV_A_B_LANDMARK_V001, shape: circle}\n", "footprints"},
		"rect without size": {"format_version: 1\nfootprints:\n  - {art_id: ENV_A_B_LANDMARK_V001, shape: rect}\n", "footprints"},
		"strip with size":   {"format_version: 1\nfootprints:\n  - {art_id: ENV_A_B_LANDMARK_V001, shape: strip, thickness_m: 0.4, size_m: [1, 1]}\n", "footprints"},
		"finer than a mm":   {"format_version: 1\nfootprints:\n  - {art_id: ENV_A_B_LANDMARK_V001, shape: rect, size_m: [1.0005, 1]}\n", "footprints"},
		"art not an ID":     {"format_version: 1\nfootprints:\n  - {art_id: tent, shape: rect, size_m: [1, 1]}\n", "art_id"},
		"no format":         {"footprints: []\n", "format_version"},
	} {
		dir := t.TempDir()
		writeMap(t, dir, sampleID, func(s string) string { return s })
		if err := os.WriteFile(filepath.Join(dir, FootprintsFile), []byte(c.src), 0o644); err != nil {
			t.Fatal(err)
		}
		set, err := Load(reg, dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if text := issuesText(set.Issues); !strings.Contains(text, FootprintsFile) || !strings.Contains(text, c.want) {
			t.Errorf("%s: no issue on %s mentioning %q; got:\n%s", name, FootprintsFile, c.want, text)
		}
	}
}
