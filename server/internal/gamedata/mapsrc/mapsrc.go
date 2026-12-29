// Package mapsrc loads the map source files data/maps/<map_id>/map.yaml
// (data/maps/README.md, P1-S05) for make data-check: schema, map ID, unique
// object IDs and, for sample maps, the consistency of the expected bake
// files. It indexes every object ID with its kind (and point-like objects
// with their circle) so configuration references can be checked
// (DEC-2026-107③). Geometry checks belong to the map baker (P1-D02).
package mapsrc

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Files inside a map directory (data/maps/README.md §1).
const (
	SourceFile   = "map.yaml"
	ExpectedBake = "expected.bake.json"
	ExpectedProb = "expected.probes.json"
	// FootprintsFile is the prop footprint table in the map directory root
	// (data/maps/README.md §2.7, P2-D18).
	FootprintsFile = "prop_footprints.yaml"
	// TestPrefix marks sample maps that configuration may not reference.
	TestPrefix = "test_"
	// TypeTestRange is map_type of a test range field (P1-D15 follow-up,
	// 总指挥 2026-12-29; data/maps/README.md §2.8).
	TypeTestRange = "TEST_RANGE"
)

// Check labels of the issues Load reports.
const (
	CheckSource   = "MAP-SOURCE"
	CheckExpected = "MAP-EXPECTED"
)

// Circle is a point-like object in millimetres.
type Circle struct {
	X, Y, R int64
}

// Map is one loaded map source.
type Map struct {
	ID             string
	File           string // slash path of map.yaml
	NavmeshVersion int64
	Type           string   // map_type: "" for an ordinary map, TypeTestRange
	SizeMM         [2]int64 // east-west, south-north
	SourceHash     string   // data/maps/README.md §4.2
	kinds          map[string]string
	circles        map[string]Circle
	routes         map[string][]geom.Pt
	nameKeys       []NameKey
	hazards        []NameKey
	artIDs         []NameKey
	propArtIDs     []NameKey
	safe           []area
}

// area is a safe zone's shape in millimetres: a circle or a polygon.
type area struct {
	circle  *Circle
	polygon []geom.Pt
}

// InSafeZone reports whether the point (x, y) mm lies in a safe zone,
// boundary included (ISS-274①: camp_point_id).
func (m *Map) InSafeZone(x, y int64) bool {
	p := geom.Pt{X: x, Y: y}
	for _, a := range m.safe {
		if a.circle != nil && geom.InCircle(geom.Pt{X: a.circle.X, Y: a.circle.Y}, a.circle.R, p) {
			return true
		}
		if len(a.polygon) >= 3 && geom.InsideOrOn(a.polygon, p) {
			return true
		}
	}
	return false
}

// areaOf reads a safe zone's circle or polygon (unreadable shapes are left
// to the schema).
func areaOf(o map[string]any) (area, bool) {
	if c, ok := o["circle"].(map[string]any); ok {
		ci, ok := circleOf(c)
		return area{circle: &ci}, ok
	}
	pts, _ := o["polygon"].([]any)
	var out area
	for _, v := range pts {
		xy, _ := v.([]any)
		if len(xy) != 2 {
			return area{}, false
		}
		x, okx := MM(xy[0])
		y, oky := MM(xy[1])
		if !okx || !oky {
			return area{}, false
		}
		out.polygon = append(out.polygon, geom.Pt{X: x, Y: y})
	}
	return out, len(out.polygon) >= 3
}

// verticesOf reads a list of [x, y] metre vertices in millimetres
// (unreadable lists are left to the schema).
func verticesOf(v any) ([]geom.Pt, bool) {
	l, _ := v.([]any)
	out := make([]geom.Pt, 0, len(l))
	for _, e := range l {
		xy, _ := e.([]any)
		if len(xy) != 2 {
			return nil, false
		}
		x, okx := MM(xy[0])
		y, oky := MM(xy[1])
		if !okx || !oky {
			return nil, false
		}
		out = append(out, geom.Pt{X: x, Y: y})
	}
	return out, len(out) > 0
}

// SlowZoneHazards lists the hazard_id of every slow zone (P2-S02), in source
// order; NameKey.Key holds the hazard ID and ID the zone ID.
func (m *Map) SlowZoneHazards() []NameKey { return m.hazards }

// NameKey is a respawn point's optional text key (DEC-2026-131②).
type NameKey struct {
	ID   string // respawn point ID
	Path string // JSON pointer of the name_key in map.yaml
	Key  string
}

// RespawnNameKeys lists the name_key of every respawn point that has one, in
// source order.
func (m *Map) RespawnNameKeys() []NameKey { return m.nameKeys }

// MarkerArtIDs lists the art_id of every marker that has one, in source
// order; NameKey.Key holds the resource ID and ID the marker ID.
func (m *Map) MarkerArtIDs() []NameKey { return m.artIDs }

// PropArtIDs lists the art_id and corner_art_id of every prop
// (data/maps/README.md §2.6), in source order; NameKey.Key holds the
// resource ID, ID the prop ID and Path names the field.
func (m *Map) PropArtIDs() []NameKey { return m.propArtIDs }

// Kind returns the object kind of an ID (data/maps/README.md §2.4).
func (m *Map) Kind(id string) (string, bool) {
	k, ok := m.kinds[id]
	return k, ok
}

// Circle returns the circle of a point-like object (spawn and respawn
// points, spawn circles, markers).
func (m *Map) Circle(id string) (Circle, bool) {
	c, ok := m.circles[id]
	return c, ok
}

// Route returns the vertices of a route in millimetres (ISS-371: a patrol
// spawn's reach is measured from its polyline).
func (m *Map) Route(id string) ([]geom.Pt, bool) {
	pts, ok := m.routes[id]
	return pts, ok
}

// SpawnCircleIDs lists the IDs of the spawn_circles section, sorted (ISS-371:
// band circles and their fixed points).
func (m *Map) SpawnCircleIDs() []string {
	var out []string
	for id, k := range m.kinds {
		if k == "spawn_circles" {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Set is every map source under a directory and the problems found.
type Set struct {
	Maps   map[string]*Map
	Issues []schema.Issue
	// Footprints is the raw prop footprint table (FootprintsFile, P2-D18),
	// nil when the directory has none; the baker parses it.
	Footprints []byte
}

// Map returns a loaded map by ID.
func (s *Set) Map(id string) (*Map, bool) {
	m, ok := s.Maps[id]
	return m, ok
}

// IDs lists the loaded map IDs, sorted.
func (s *Set) IDs() []string {
	out := make([]string, 0, len(s.Maps))
	for id := range s.Maps {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Load reads every <dir>/<map_id>/map.yaml. A missing dir is an empty set;
// problems with individual maps are Issues, not errors. A map that fails its
// schema is still indexed as far as it can be read.
func Load(reg *schema.Registry, dir string) (*Set, error) {
	set := &Set{Maps: map[string]*Map{}}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return set, nil
	}
	if err != nil {
		return nil, fmt.Errorf("map sources %s: %w", dir, err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		src := filepath.Join(dir, e.Name(), SourceFile)
		if _, err := os.Stat(src); err != nil {
			set.Issues = append(set.Issues, schema.Issue{Check: CheckSource, File: filepath.ToSlash(src), Message: "map directory without " + SourceFile})
			continue
		}
		m, issues := loadOne(reg, filepath.Join(dir, e.Name()), e.Name())
		set.Issues = append(set.Issues, issues...)
		if m != nil {
			set.Maps[m.ID] = m
		}
	}
	var issues []schema.Issue
	set.Footprints, issues = loadFootprints(reg, dir)
	set.Issues = append(set.Issues, issues...)
	return set, nil
}

// FootprintsDocument names the footprint table schema
// data/schema/maps/prop_footprints.schema.yaml.
const FootprintsDocument = "maps/prop_footprints"

// loadFootprints reads and validates the prop footprint table; a directory
// without it has none.
func loadFootprints(reg *schema.Registry, dir string) ([]byte, []schema.Issue) {
	file := filepath.ToSlash(filepath.Join(dir, FootprintsFile))
	raw, err := os.ReadFile(filepath.Join(dir, FootprintsFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, []schema.Issue{{Check: CheckSource, File: file, Message: err.Error()}}
	}
	doc, err := yamlx.Parse(raw)
	if err != nil {
		return raw, []schema.Issue{{Check: CheckSource, File: file, Message: err.Error()}}
	}
	return raw, reg.ValidateDocument(FootprintsDocument, file, doc)
}

func loadOne(reg *schema.Registry, dir, name string) (*Map, []schema.Issue) {
	file := filepath.ToSlash(filepath.Join(dir, SourceFile))
	raw, err := os.ReadFile(filepath.Join(dir, SourceFile))
	if err != nil {
		return nil, []schema.Issue{{Check: CheckSource, File: file, Message: err.Error()}}
	}
	doc, err := yamlx.Parse(raw)
	if err != nil {
		return nil, []schema.Issue{{Check: CheckSource, File: file, Message: err.Error()}}
	}
	issues := reg.ValidateDocument(schema.MapDocument, file, doc)
	root, _ := doc.(map[string]any)
	m := index(root, file)
	m.SourceHash = sourceHash(doc)
	if m.ID != name {
		issues = append(issues, schema.Issue{Check: CheckSource, File: file, Path: "/map_id",
			Message: fmt.Sprintf("map_id %q differs from its directory %q", m.ID, name)})
	}
	issues = append(issues, m.duplicates(root)...)
	issues = append(issues, checkExpected(dir, m)...)
	return m, issues
}

// sections are the object lists of a map source and their kinds
// (data/maps/README.md §2.4); markers take markers/<marker_type>.
var sections = []string{"blockers", "safe_zones", "spawn_points", "respawn_points", "spawn_circles", "routes", "camera_zones", "markers", "slow_zones",
	"props"}

// pointSections hold point-like objects (x_m, y_m, radius_m).
var pointSections = map[string]bool{"spawn_points": true, "respawn_points": true, "spawn_circles": true, "markers": true}

func index(root map[string]any, file string) *Map {
	m := &Map{File: file, kinds: map[string]string{}, circles: map[string]Circle{},
		routes: map[string][]geom.Pt{}}
	m.ID, _ = root["map_id"].(string)
	m.NavmeshVersion, _ = root["navmesh_version"].(int64)
	m.Type, _ = root["map_type"].(string)
	size, _ := root["size_m"].(map[string]any)
	m.SizeMM[0], _ = MM(size["x_m"])
	m.SizeMM[1], _ = MM(size["y_m"])
	for _, sec := range sections {
		items, _ := root[sec].([]any)
		for i, it := range items {
			o, _ := it.(map[string]any)
			id, _ := o["id"].(string)
			if id == "" {
				continue
			}
			if k, ok := o["name_key"].(string); ok && sec == "respawn_points" {
				m.nameKeys = append(m.nameKeys, NameKey{ID: id, Path: fmt.Sprintf("/respawn_points/%d/name_key", i), Key: k})
			}
			if h, ok := o["hazard_id"].(string); ok && sec == "slow_zones" {
				m.hazards = append(m.hazards, NameKey{ID: id, Path: fmt.Sprintf("/slow_zones/%d/hazard_id", i), Key: h})
			}
			if a, ok := o["art_id"].(string); ok && sec == "markers" {
				m.artIDs = append(m.artIDs, NameKey{ID: id, Path: fmt.Sprintf("/markers/%d/art_id", i), Key: a})
			}
			if sec == "props" {
				m.indexPropArt(o, id, i)
			}
			if _, dup := m.kinds[id]; !dup {
				m.kinds[id] = kindOf(sec, o)
			}
			if c, ok := circleOf(o); ok && pointSections[sec] {
				m.circles[id] = c
			}
			if pts, ok := verticesOf(o["points"]); ok && sec == "routes" {
				m.routes[id] = pts
			}
			if a, ok := areaOf(o); ok && sec == "safe_zones" {
				m.safe = append(m.safe, a)
			}
		}
	}
	return m
}

func (m *Map) indexPropArt(o map[string]any, id string, i int) {
	for _, field := range []string{"art_id", "corner_art_id"} {
		if a, ok := o[field].(string); ok {
			m.propArtIDs = append(m.propArtIDs, NameKey{ID: id, Path: fmt.Sprintf("/props/%d/%s", i, field), Key: a})
		}
	}
}

func kindOf(section string, o map[string]any) string {
	if section == "markers" {
		t, _ := o["marker_type"].(string)
		return section + "/" + t
	}
	return section
}

func circleOf(o map[string]any) (Circle, bool) {
	x, okx := MM(o["x_m"])
	y, oky := MM(o["y_m"])
	r, okr := MM(o["radius_m"])
	return Circle{X: x, Y: y, R: r}, okx && oky && okr
}

// duplicates reports IDs used more than once anywhere in the map.
func (m *Map) duplicates(root map[string]any) []schema.Issue {
	seen := map[string]string{}
	var out []schema.Issue
	for _, sec := range sections {
		items, _ := root[sec].([]any)
		for i, it := range items {
			o, _ := it.(map[string]any)
			id, _ := o["id"].(string)
			if id == "" {
				continue
			}
			at := fmt.Sprintf("/%s/%d", sec, i)
			if prev, dup := seen[id]; dup {
				out = append(out, schema.Issue{Check: CheckSource, File: m.File, Path: at,
					Message: fmt.Sprintf("object ID %s is already used at %s (IDs are unique within a map)", id, prev)})
				continue
			}
			seen[id] = at
		}
	}
	return out
}

// relFile names a file next to the map source.
func relFile(m *Map, name string) string { return path.Join(path.Dir(m.File), name) }
