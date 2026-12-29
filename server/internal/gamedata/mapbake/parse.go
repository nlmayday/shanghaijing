package mapbake

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Pt is a point in integer millimetres.
type Pt = rgeom.Pt

// pt builds a Pt; Pt is declared in another package, so literals are keyed.
func pt(x, y int64) Pt { return Pt{X: x, Y: y} }

// Circle is a circle in integer millimetres.
type Circle struct {
	C Pt
	R int64
}

// Shape is a circle or a polygon (as written in the source).
type Shape struct {
	Circle  *Circle
	Polygon []Pt
}

// Zone is a camera zone.
type Zone struct {
	ID    string
	Shape Shape
	Zoom  any // int64 or yamlx.Decimal, carried to the product as written
}

// Blocker is an L1 blocker polygon as written.
type Blocker struct {
	ID      string
	Polygon []Pt
}

// SafeZone is a safe zone.
type SafeZone struct {
	ID                                    string
	Shape                                 Shape
	ProjectileRule, SummonRule, NoticeKey string
}

// SlowZone is a server-judged slow area (P2-S02 slow_zones; its effect is
// the world/hazard_zones row HazardID names).
type SlowZone struct {
	ID       string
	HazardID string
	Shape    Shape
}

// Spot is a player spawn or respawn point.
type Spot struct {
	ID          string
	Circle      Circle
	RotationDeg int64
	// NameKey is the optional text key of a respawn point (DEC-2026-131②).
	NameKey string
}

// SpawnCircle is a spawn pool circle.
type SpawnCircle struct {
	ID      string
	Circle  Circle
	Enabled bool
	// DevOnly marks a dev/test-only circle (the dev training spot), carried
	// as dev_only in the product; it keeps the camp gap rule (ISS-304).
	DevOnly bool
	// Tutorial marks the tutorial fox circle (ISS-330, controller
	// 2026-12-25): it keeps only the tutorial safe-zone gap. Not carried in
	// the product.
	Tutorial bool
	// Band marks a spawn band circle: another spawn circle extends its ID
	// with _<number> (sp_qh_c → sp_qh_c_01). It is only drawn on the minimap
	// (ISS-371c, 总指挥 2026-12-28); the footprint, camp gap and prop rules
	// measure its fixed points instead. Not carried in the product.
	Band bool
}

// Route is a polyline.
type Route struct {
	ID      string
	Type    string
	Points  []Pt
	Enabled bool
}

// Marker is any other point-like object.
type Marker struct {
	ID      string
	Type    string
	Circle  Circle
	Enabled bool
	// ArtID is the optional art resource ID (landmark art); empty when not
	// written, and then the product has no art_id key.
	ArtID string
	// FacingDeg is the optional facing (integer degrees, 0 east,
	// counter-clockwise, like rotation_deg); nil when not written, and then
	// the product has no facing_deg key.
	FacingDeg *int64
}

// Ground materials of the ground layer (DEC-2026-149); DefaultGround is the
// material of everything the layer does not cover.
const DefaultGround = "grass"

var groundMaterials = map[string]bool{"grass": true, "dirt": true, "stone": true, "shallow_water": true,
	// City paving (P2-D17, ENV_TOWN01_CITY_ATLAS_V001): client-only like the rest.
	"street": true, "plaza": true, "courtyard": true, "verge": true,
	// Marsh ground (w02, ENV_W02_MARSH_ATLAS_V001): client-only too.
	"dry": true, "mud": true, "bank": true, "bog": true, "deep": true,
	// Plank road (w02, atlas row 6, 总指挥 2026-12-29): walkable paint, client-only; the
	// transitions plank>shallow_water/bank/dry/mud are client-side pairs of existing materials.
	"plank": true,
	// Volcanic ground (w03 赤炎山, 总指挥 2026-12-25): client-only too; rift is
	// the paint of a damage zone, magma only ever inside a blocker.
	"ash": true, "cinder": true, "basalt": true, "crust": true, "magma": true, "rift": true, "slab": true}

// groundMaterialList is the allowed set, sorted, for error messages.
func groundMaterialList() string {
	names := make([]string, 0, len(groundMaterials))
	for m := range groundMaterials {
		names = append(names, m)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// GroundArea is a material polygon of the ground layer.
type GroundArea struct {
	Material string
	Polygon  []Pt
}

// GroundPath is a material polyline of a given width.
type GroundPath struct {
	Material string
	Width    int64
	Points   []Pt
}

// Ground is the optional ground layer: only the client reads it.
type Ground struct {
	Default string
	Areas   []GroundArea
	Paths   []GroundPath
}

// Map is a parsed map source in millimetres (data/maps/README.md §2).
type Map struct {
	ID             string
	Type           string // map_type: "" for an ordinary map, TypeTestRange
	NavmeshVersion int64
	Size           Pt
	SourceHash     string
	CameraZoom     any // nil when not written
	CameraZones    []Zone
	Ground         *Ground // nil when the source has no ground layer
	Blockers       []Blocker
	SafeZones      []SafeZone
	SlowZones      []SlowZone
	SpawnPoints    []Spot
	RespawnPoints  []Spot
	SpawnCircles   []SpawnCircle
	Routes         []Route
	Markers        []Marker
	Props          []Prop        // expanded decorative pieces (never block)
	ProbeSegments  []SegmentSpec // hand-picked probe segments (README §5.1)
}

// MainLoopRoute is the route type the blocker distance rule applies to;
// ExtractionMarker the marker type the walking-time rule measures to.
const (
	// TypeTestRange is map_type of a test range field (P1-D15 follow-up,
	// 总指挥 2026-12-29; README §2.8): the game server opens private test
	// ranges on it and lists it nowhere a player sees.
	TypeTestRange    = "TEST_RANGE"
	MainLoopRoute    = "MAIN_LOOP"
	ExtractionMarker = "EXTRACTION"
)

// Parse reads a map source. It expects a source that passed the map schema
// (shj-mapbake validates it first) and reports shape errors with their path.
func Parse(src []byte) (*Map, error) {
	doc, err := yamlx.Parse(src)
	if err != nil {
		return nil, err
	}
	root, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("map source is not a mapping")
	}
	p := &parser{}
	m := &Map{SourceHash: gamedata.TreeHash(doc), CameraZoom: root["camera_zoom"]}
	m.ID = p.str(root, "map_id", "")
	m.NavmeshVersion = p.int(root, "navmesh_version", "")
	if _, ok := root["map_type"]; ok {
		if m.Type = p.str(root, "map_type", ""); m.Type != TypeTestRange {
			p.fail("map_type", "map_type %q is not %s", m.Type, TypeTestRange)
		}
	}
	size, _ := root["size_m"].(map[string]any)
	m.Size = pt(p.mm(size, "x_m", "size_m"), p.mm(size, "y_m", "size_m"))
	for _, o := range p.list(root, "camera_zones") {
		m.CameraZones = append(m.CameraZones, Zone{ID: p.id(o), Shape: p.shape(o), Zoom: o["zoom"]})
	}
	if g, ok := root["ground"].(map[string]any); ok {
		m.Ground = p.ground(g)
	}
	for _, o := range p.list(root, "blockers") {
		m.Blockers = append(m.Blockers, Blocker{ID: p.id(o), Polygon: p.points(o["polygon"], p.id(o))})
	}
	for _, o := range p.list(root, "safe_zones") {
		id := p.id(o)
		m.SafeZones = append(m.SafeZones, SafeZone{ID: id, Shape: p.shape(o),
			ProjectileRule: p.str(o, "projectile_rule", id), SummonRule: p.str(o, "summon_rule", id),
			NoticeKey: p.str(o, "enter_exit_notice_key", id)})
	}
	for _, o := range p.list(root, "slow_zones") {
		id := p.id(o)
		m.SlowZones = append(m.SlowZones, SlowZone{ID: id, HazardID: p.str(o, "hazard_id", id), Shape: p.shape(o)})
	}
	m.SpawnPoints = p.spots(root, "spawn_points")
	m.RespawnPoints = p.spots(root, "respawn_points")
	for _, o := range p.list(root, "spawn_circles") {
		devOnly, _ := o["dev_only"].(bool)
		tutorial, _ := o["tutorial"].(bool)
		m.SpawnCircles = append(m.SpawnCircles, SpawnCircle{ID: p.id(o), Circle: p.circle(o, p.id(o)), Enabled: enabled(o),
			DevOnly: devOnly, Tutorial: tutorial})
	}
	markBands(m)
	for _, o := range p.list(root, "routes") {
		id := p.id(o)
		m.Routes = append(m.Routes, Route{ID: id, Type: p.str(o, "route_type", id), Points: p.points(o["points"], id), Enabled: enabled(o)})
	}
	for _, o := range p.list(root, "markers") {
		id := p.id(o)
		art, _ := o["art_id"].(string) // optional; Schema checks the form
		mk := Marker{ID: id, Type: p.str(o, "marker_type", id), Circle: p.circle(o, id), Enabled: enabled(o), ArtID: art}
		if _, ok := o["facing_deg"]; ok { // optional; Schema checks the range
			f := p.int(o, "facing_deg", id)
			mk.FacingDeg = &f
		}
		m.Markers = append(m.Markers, mk)
	}
	m.Props = p.props(root)
	for i, o := range p.list(root, "probe_segments") {
		at := fmt.Sprintf("probe_segments[%d]", i)
		ends := p.points([]any{o["a"], o["b"]}, at)
		if len(ends) == 2 {
			m.ProbeSegments = append(m.ProbeSegments, SegmentSpec{Name: p.str(o, "name", at), A: ends[0], B: ends[1]})
		}
	}
	if p.err != nil {
		return nil, fmt.Errorf("map source %s: %w", m.ID, p.err)
	}
	return m, nil
}

// parser keeps the first shape error.
type parser struct{ err error }

func (p *parser) fail(at, format string, args ...any) {
	if p.err == nil {
		if at != "" {
			format = at + ": " + format
		}
		p.err = fmt.Errorf(format, args...)
	}
}

func (p *parser) list(root map[string]any, key string) []map[string]any {
	raw, _ := root[key].([]any)
	out := make([]map[string]any, 0, len(raw))
	for i, it := range raw {
		o, ok := it.(map[string]any)
		if !ok {
			p.fail(fmt.Sprintf("%s[%d]", key, i), "not a mapping")
			continue
		}
		out = append(out, o)
	}
	return out
}

func (p *parser) id(o map[string]any) string {
	id, ok := o["id"].(string)
	if !ok || id == "" {
		p.fail("", "object without id")
	}
	return id
}

func (p *parser) str(o map[string]any, key, at string) string {
	s, ok := o[key].(string)
	if !ok {
		p.fail(at, "%s missing or not a string", key)
	}
	return s
}

func (p *parser) int(o map[string]any, key, at string) int64 {
	n, ok := o[key].(int64)
	if !ok {
		p.fail(at, "%s missing or not an integer", key)
	}
	return n
}

func (p *parser) mm(o map[string]any, key, at string) int64 {
	n, ok := mapsrc.MM(o[key])
	if !ok {
		p.fail(at, "%s missing or not a metre value with at most three decimals", key)
	}
	return n
}

func (p *parser) circle(o map[string]any, at string) Circle {
	return Circle{C: pt(p.mm(o, "x_m", at), p.mm(o, "y_m", at)), R: p.mm(o, "radius_m", at)}
}

func (p *parser) shape(o map[string]any) Shape {
	id, _ := o["id"].(string)
	if c, ok := o["circle"].(map[string]any); ok {
		cc := p.circle(c, id)
		return Shape{Circle: &cc}
	}
	if _, ok := o["polygon"]; ok {
		return Shape{Polygon: p.points(o["polygon"], id)}
	}
	p.fail(id, "neither circle nor polygon")
	return Shape{}
}

func (p *parser) points(v any, at string) []Pt {
	raw, ok := v.([]any)
	if !ok {
		p.fail(at, "point list missing")
		return nil
	}
	out := make([]Pt, 0, len(raw))
	for i, it := range raw {
		xy, ok := it.([]any)
		if !ok || len(xy) != 2 {
			p.fail(at, "point %d is not [x, y]", i)
			continue
		}
		x, okx := mapsrc.MM(xy[0])
		y, oky := mapsrc.MM(xy[1])
		if !okx || !oky {
			p.fail(at, "point %d is not in metres with at most three decimals", i)
		}
		out = append(out, pt(x, y))
	}
	return out
}

// material reads a ground material; the default applies when key is absent
// and def is not empty.
func (p *parser) material(o map[string]any, key, at, def string) string {
	v, present := o[key]
	if !present && def != "" {
		return def
	}
	s, _ := v.(string)
	if !groundMaterials[s] {
		p.fail(at, "%s %v is not one of %s", key, v, groundMaterialList())
	}
	return s
}

func (p *parser) ground(g map[string]any) *Ground {
	out := &Ground{Default: p.material(g, "default", "ground", DefaultGround)}
	for i, o := range p.list(g, "areas") {
		at := fmt.Sprintf("ground.areas[%d]", i)
		out.Areas = append(out.Areas, GroundArea{Material: p.material(o, "material", at, ""), Polygon: p.points(o["polygon"], at)})
	}
	for i, o := range p.list(g, "paths") {
		at := fmt.Sprintf("ground.paths[%d]", i)
		w := p.mm(o, "width_m", at)
		if w <= 0 {
			p.fail(at, "width_m must be greater than 0")
		}
		out.Paths = append(out.Paths, GroundPath{Material: p.material(o, "material", at, ""), Width: w, Points: p.points(o["points"], at)})
	}
	return out
}

func (p *parser) spots(root map[string]any, key string) []Spot {
	var out []Spot
	for _, o := range p.list(root, key) {
		id := p.id(o)
		nameKey, _ := o["name_key"].(string) // respawn points only; Schema checks the type
		out = append(out, Spot{ID: id, Circle: p.circle(o, id), RotationDeg: p.int(o, "rotation_deg", id), NameKey: nameKey})
	}
	return out
}

func enabled(o map[string]any) bool {
	b, ok := o["enabled"].(bool)
	return !ok || b
}

var bandPointID = regexp.MustCompile(`^(.+)_[0-9]+$`)

// markBands sets Band on every spawn circle another spawn circle extends
// with _<number>.
func markBands(m *Map) {
	parents := map[string]bool{}
	for _, s := range m.SpawnCircles {
		if sub := bandPointID.FindStringSubmatch(s.ID); sub != nil {
			parents[sub[1]] = true
		}
	}
	for i := range m.SpawnCircles {
		m.SpawnCircles[i].Band = parents[m.SpawnCircles[i].ID]
	}
}
