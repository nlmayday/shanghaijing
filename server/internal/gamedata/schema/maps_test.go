package schema

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P1-S05 / DEC-2026-107③: the map source schema is a document schema, and
// configuration fields that name map points or areas declare x-map-ref.

func TestMapSourceSchema(t *testing.T) {
	reg := repoRegistry(t)
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "maps", "test_s05_square", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if is := reg.ValidateDocument(MapDocument, "test_s05_square/map.yaml", doc); len(is) != 0 {
		t.Fatalf("sample map rejected:\n%s", issuesText(is))
	}
	if _, ok := reg.Table(MapDocument); ok {
		t.Error("the map source schema must not be a configuration table")
	}
}

func TestMapRefsDeclared(t *testing.T) {
	reg := repoRegistry(t)
	cases := []struct {
		table string
		row   map[string]any
		path  string
		kind  string
	}{
		{"world/maps", map[string]any{"map_id": "m", "respawn_refs": []any{"r1"}}, "/respawn_refs/0", "respawn_points"},
		{"world/maps", map[string]any{"map_id": "m", "extraction_refs": []any{"x1"}}, "/extraction_refs/0", "markers/EXTRACTION"},
		{"world/spawn_groups", map[string]any{"map_id": "m", "points": []any{"c1"}}, "/points/0", "spawn_circles"},
	}
	for _, c := range cases {
		tb, ok := reg.Table(c.table)
		if !ok {
			t.Fatalf("no table %s", c.table)
		}
		var found bool
		for _, r := range tb.Refs(c.row) {
			if r.Path == c.path && r.Kind == RefMap && r.Target == c.kind {
				found = true
			}
		}
		if !found {
			t.Errorf("%s %s: no map reference of kind %s in %+v", c.table, c.path, c.kind, tb.Refs(c.row))
		}
	}
}
