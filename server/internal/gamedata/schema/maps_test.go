package schema

import (
	"os"
	"path/filepath"
	"strings"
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

// DEC-2026-111①: probe_segments is an optional list of named segments with
// two end points in metres.
func TestMapSourceSchemaProbeSegments(t *testing.T) {
	reg := repoRegistry(t)
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "maps", "test_s05_square", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	base := string(src)
	if i := strings.Index(base, "\nprobe_segments:"); i >= 0 {
		base = base[:i+1]
	}
	cases := []struct {
		name, seg string
		ok        bool
	}{
		{"valid", "{name: s1, a: [1, 2.5], b: [3, 4]}", true},
		{"missing b", "{name: s1, a: [1, 2]}", false},
		{"extra key", "{name: s1, a: [1, 2], b: [3, 4], blocked: true}", false},
		{"negative coordinate", "{name: s1, a: [-1, 2], b: [3, 4]}", false},
		{"bad name", "{name: S1, a: [1, 2], b: [3, 4]}", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, err := yamlx.Parse([]byte(base + "probe_segments:\n  - " + c.seg + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			is := reg.ValidateDocument(MapDocument, "m/map.yaml", doc)
			if (len(is) == 0) != c.ok {
				t.Fatalf("valid=%v, want %v:\n%s", len(is) == 0, c.ok, issuesText(is))
			}
		})
	}
}

// DEC-2026-131②: respawn_points take an optional name_key (a text key);
// spawn_points do not.
func TestMapSourceSchemaRespawnNameKey(t *testing.T) {
	reg := repoRegistry(t)
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "maps", "test_s05_square", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	const line = "{id: respawn_camp, x_m: 4, y_m: 2, radius_m: 1, rotation_deg: 90}"
	if !strings.Contains(string(src), line) {
		t.Fatalf("sample map has no line %s", line)
	}
	cases := []struct {
		name, repl string
		ok         bool
	}{
		{"valid", "{id: respawn_camp, name_key: loc.map.fx.respawn_camp, x_m: 4, y_m: 2, radius_m: 1, rotation_deg: 90}", true},
		{"absent", line, true},
		{"uppercase key", "{id: respawn_camp, name_key: Loc.Map, x_m: 4, y_m: 2, radius_m: 1, rotation_deg: 90}", false},
		{"not a string", "{id: respawn_camp, name_key: 5, x_m: 4, y_m: 2, radius_m: 1, rotation_deg: 90}", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, err := yamlx.Parse([]byte(strings.Replace(string(src), line, c.repl, 1)))
			if err != nil {
				t.Fatal(err)
			}
			is := reg.ValidateDocument(MapDocument, "m/map.yaml", doc)
			if (len(is) == 0) != c.ok {
				t.Fatalf("valid=%v, want %v:\n%s", len(is) == 0, c.ok, issuesText(is))
			}
		})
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
