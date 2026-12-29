// Package mapdata loads a baked map (data/maps/README.md §4, P1-S05/P1-D02)
// for the world runtime and answers the map loop's questions: can a
// character stand here, is this step blocked, which safe zone is this, where
// are the spawn, respawn and pool points (P1-A02).
//
// Every judgement is in integer millimetres on the blocker edge table
// (README §4.5); the 0.5 m grid is only for path finding (README §4.3, see
// package nav). A loaded Map is immutable and safe to share between map
// loops; its queries do not allocate.
package mapdata

import (
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Point is a position in integer millimetres, x east, y north, origin at
// the south-west corner (docs/architecture/world-projection.md §1). It is
// the point type of rules/geom, whose predicates answer every judgement.
type Point = geom.Pt

// pt builds a Point; Point is declared in another package, so literals are
// keyed.
func pt(x, y int64) Point { return Point{X: x, Y: y} }

// Load and configuration errors; test with errors.Is.
var (
	ErrNotConfigured  = errors.New("mapdata: map has no active world/maps row")
	ErrNoSceneType    = errors.New("mapdata: map has no valid scene type")
	ErrBakeFormat     = errors.New("mapdata: malformed bake product")
	ErrContentHash    = errors.New("mapdata: bake content_hash does not match its content")
	ErrSourceHash     = errors.New("mapdata: bake source_hash does not match the map source")
	ErrNavmeshVersion = errors.New("mapdata: bake navmesh_version differs from configuration")
	ErrTestRange      = errors.New("mapdata: map type does not match the loader (test range field or open-world map)")
)

// TypeTestRange is map_type of a test range field (P1-D15 follow-up,
// 总指挥 2026-12-29; data/maps/README.md §2.8): the world opens private test
// ranges on it and lists it nowhere a player sees.
const TypeTestRange = "TEST_RANGE"

// Spot is a player spawn or respawn point.
type Spot struct {
	ID          string
	Center      Point
	RadiusMM    int64
	RotationDeg int64 // 0 east, counter-clockwise
	// NameKey is a respawn point's display name key; empty when the map
	// source gives none (the client shows the generic 就近复活点).
	NameKey string
}

// Circle is a spawn pool circle (world/spawn_groups.points refers to it).
type Circle struct {
	ID       string
	Center   Point
	RadiusMM int64
	Enabled  bool
}

// Marker is any other point object (exits, extraction points, elites…).
type Marker struct {
	ID       string
	Type     string
	Center   Point
	RadiusMM int64
	Enabled  bool
	// FacingMdeg is the optional facing in millidegrees (map facing_deg × 1000, 0 east,
	// counter-clockwise; 0 when the source gives none).
	FacingMdeg uint32
}

// SafeZone is a safe zone and its rules; its shape stays inside the Map.
type SafeZone struct {
	ID             string
	ProjectileRule string
	SummonRule     string
	NoticeKey      string
}

type safeShape struct {
	zone    SafeZone
	circle  bool
	center  Point
	radius  int64
	polygon []Point
}

// Map is a loaded, verified bake product with its scene from configuration.
type Map struct {
	scene         Scene
	typ           string // map_type: "" or TypeTestRange
	size          Point
	grid          Grid
	blockers      []blocker
	edges         []edge
	index         index
	safe          []safeShape
	slow          []slowShape
	spawnPoints   []Spot
	respawnPoints []Spot
	spawnCircles  []Circle
	markers       []Marker
	routes        []route
}

// route is an enabled route polyline (P2-A10: patrol routes).
type route struct {
	id  string
	pts []Point
}

// ID is the map ID.
func (m *Map) ID() string { return m.scene.MapID }

// Type is the map type (map_type): "" for an ordinary map, TypeTestRange
// for a test range field.
func (m *Map) Type() string { return m.typ }

// IsTestRange reports a test range field (map_type TEST_RANGE).
func (m *Map) IsTestRange() bool { return m.typ == TypeTestRange }

// SceneType is the PK scene type from world/maps (pk/scene_rules).
func (m *Map) SceneType() string { return m.scene.SceneType }

// NavmeshVersion is the geometry version.
func (m *Map) NavmeshVersion() int64 { return m.scene.NavmeshVersion }

// Size is the map extent; the map is [0, X] × [0, Y].
func (m *Map) Size() Point { return m.size }

// Grid is the 0.5 m navigation grid, for path finding only.
func (m *Map) Grid() *Grid { return &m.grid }

// SpawnPoints lists the player spawn points in source order (a copy).
func (m *Map) SpawnPoints() []Spot { return append([]Spot(nil), m.spawnPoints...) }

// RespawnPoints lists the respawn points in source order (a copy).
func (m *Map) RespawnPoints() []Spot { return append([]Spot(nil), m.respawnPoints...) }

// RespawnPoint finds a respawn point by ID (world/maps.respawn_refs).
func (m *Map) RespawnPoint(id string) (Spot, bool) { return findByID(m.respawnPoints, id, spotID) }

// SpawnPoint finds a player spawn point by ID.
func (m *Map) SpawnPoint(id string) (Spot, bool) { return findByID(m.spawnPoints, id, spotID) }

// SpawnCircles lists the spawn pool circles in source order (a copy).
func (m *Map) SpawnCircles() []Circle { return append([]Circle(nil), m.spawnCircles...) }

// SpawnCircle finds a spawn pool circle by ID.
func (m *Map) SpawnCircle(id string) (Circle, bool) {
	return findByID(m.spawnCircles, id, func(c Circle) string { return c.ID })
}

// Route finds an enabled route's polyline by ID (03_content/10 §5.1
// 稀有巡线). The slice is the map's own, shared: read only.
func (m *Map) Route(id string) ([]Point, bool) {
	r, ok := findByID(m.routes, id, func(r route) string { return r.id })
	return r.pts, ok
}

// Marker finds a marker by ID.
// Markers lists the markers in source order (a copy).
func (m *Map) Markers() []Marker { return append([]Marker(nil), m.markers...) }

// Marker returns the marker with id.
func (m *Map) Marker(id string) (Marker, bool) {
	return findByID(m.markers, id, func(mk Marker) string { return mk.ID })
}

// SafeZones lists the safe zones in source order.
func (m *Map) SafeZones() []SafeZone {
	out := make([]SafeZone, len(m.safe))
	for i, s := range m.safe {
		out[i] = s.zone
	}
	return out
}

// SafeZone finds a safe zone by ID.
func (m *Map) SafeZone(id string) (SafeZone, bool) {
	for _, s := range m.safe {
		if s.zone.ID == id {
			return s.zone, true
		}
	}
	return SafeZone{}, false
}

// SafeZoneAt returns the first safe zone (source order) containing p,
// boundary included.
func (m *Map) SafeZoneAt(p Point) (SafeZone, bool) {
	for i := range m.safe {
		s := &m.safe[i]
		if s.circle {
			if geom.InCircle(s.center, s.radius, p) {
				return s.zone, true
			}
		} else if geom.InsideOrOn(s.polygon, p) {
			return s.zone, true
		}
	}
	return SafeZone{}, false
}

// InSafeZone reports whether p lies in any safe zone.
func (m *Map) InSafeZone(p Point) bool {
	_, ok := m.SafeZoneAt(p)
	return ok
}

func spotID(s Spot) string { return s.ID }

func findByID[T any](list []T, id string, key func(T) string) (T, bool) {
	for _, v := range list {
		if key(v) == id {
			return v, true
		}
	}
	var zero T
	return zero, false
}
