package mapdata

import (
	"encoding/json"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// bakeFormat is the bake product version this loader reads
// (data/maps/README.md §4.2).
const bakeFormat = 1

// Grid characters (README §4.3).
const (
	walkableCell = '.'
	blockedCell  = '#'
)

// Options are the inputs Load checks the bake against.
type Options struct {
	// Scene comes from configuration (SceneOf); a map without a scene type
	// does not load.
	Scene Scene
	// Source is the map source map.yaml when it is at hand (development,
	// tests): the bake's source_hash must match it. Nil skips that check;
	// content_hash is always checked (README §4.2).
	Source []byte
}

type mmPoint [2]int64

type circleMM struct {
	X int64 `json:"x_mm"`
	Y int64 `json:"y_mm"`
	R int64 `json:"radius_mm"`
}

type bakeFile struct {
	BakeFormat     int64  `json:"bake_format"`
	MapID          string `json:"map_id"`
	NavmeshVersion int64  `json:"navmesh_version"`
	MapType        string `json:"map_type"`
	SourceHash     string `json:"source_hash"`
	Size           struct {
		X int64 `json:"x_mm"`
		Y int64 `json:"y_mm"`
	} `json:"size_mm"`
	Grid struct {
		CellMM   int64    `json:"cell_mm"`
		Cols     int      `json:"cols"`
		Rows     int      `json:"rows"`
		Walkable []string `json:"walkable"`
	} `json:"grid"`
	Blockers []struct {
		ID    string     `json:"id"`
		Edges [][4]int64 `json:"edges_mm"`
	} `json:"blockers"`
	SafeZones []struct {
		ID             string    `json:"id"`
		Circle         *circleMM `json:"circle_mm"`
		Polygon        []mmPoint `json:"polygon_mm"`
		ProjectileRule string    `json:"projectile_rule"`
		SummonRule     string    `json:"summon_rule"`
		NoticeKey      string    `json:"enter_exit_notice_key"`
	} `json:"safe_zones"`
	SlowZones []struct {
		ID       string    `json:"id"`
		HazardID string    `json:"hazard_id"`
		Circle   *circleMM `json:"circle_mm"`
		Polygon  []mmPoint `json:"polygon_mm"`
	} `json:"slow_zones"`
	SpawnPoints   []spotFile `json:"spawn_points"`
	RespawnPoints []spotFile `json:"respawn_points"`
	SpawnCircles  []struct {
		ID string `json:"id"`
		circleMM
		Enabled bool `json:"enabled"`
	} `json:"spawn_circles"`
	Markers []struct {
		ID   string `json:"id"`
		Type string `json:"marker_type"`
		circleMM
		Enabled   bool   `json:"enabled"`
		FacingDeg uint32 `json:"facing_deg"`
	} `json:"markers"`
	Routes []struct {
		ID      string    `json:"id"`
		Type    string    `json:"route_type"`
		Enabled bool      `json:"enabled"`
		Points  []mmPoint `json:"points_mm"`
	} `json:"routes"`
}

type spotFile struct {
	ID string `json:"id"`
	circleMM
	RotationDeg int64 `json:"rotation_deg"`
	// NameKey is a respawn point's display name key (name_key, DEC-2026-131;
	// absent until the map format carries it).
	NameKey string `json:"name_key"`
}

// Load verifies a bake product map.bake.json and builds the Map. It fails,
// returning no Map, when the scene has no scene type, the content hash or
// (with Options.Source) the source hash does not match, or the bake's map ID
// or navmesh version differs from the scene. A test range field (map_type
// TEST_RANGE) is ErrTestRange: it loads only with LoadTestRange. There is
// no fallback to an older bake.
func Load(bake []byte, opt Options) (*Map, error) {
	if opt.Scene.SceneType == "" {
		return nil, fmt.Errorf("%w: map %s", ErrNoSceneType, opt.Scene.MapID)
	}
	f, err := readBake(bake, opt.Source)
	if err != nil {
		return nil, err
	}
	if f.MapType == TypeTestRange {
		return nil, fmt.Errorf("%w: map %s is a test range field, not an open-world map", ErrTestRange, f.MapID)
	}
	if f.MapID != opt.Scene.MapID {
		return nil, fmt.Errorf("%w: bake is map %q, configuration wants %q", ErrBakeFormat, f.MapID, opt.Scene.MapID)
	}
	if f.NavmeshVersion != opt.Scene.NavmeshVersion {
		return nil, fmt.Errorf("%w: map %s bake %d, configuration %d", ErrNavmeshVersion, f.MapID, f.NavmeshVersion, opt.Scene.NavmeshVersion)
	}
	return build(f, opt.Scene)
}

// LoadTestRange verifies the bake of a test range field (map_type
// TEST_RANGE, P1-D15 follow-up; data/maps/README.md §2.8) and builds its
// Map. A test range has no world/maps row: its scene is the bake's map ID
// and navmesh version, without a scene type. Any other bake is
// ErrTestRange. source is checked against source_hash when not nil.
func LoadTestRange(bake, source []byte) (*Map, error) {
	f, err := readBake(bake, source)
	if err != nil {
		return nil, err
	}
	if f.MapType != TypeTestRange {
		return nil, fmt.Errorf("%w: map %s has map_type %q, not %s", ErrTestRange, f.MapID, f.MapType, TypeTestRange)
	}
	return build(f, Scene{MapID: f.MapID, NavmeshVersion: f.NavmeshVersion})
}

// readBake checks the hashes and the bake format and decodes the product.
func readBake(bake, source []byte) (*bakeFile, error) {
	if err := verifyHashes(bake, source); err != nil {
		return nil, err
	}
	var f bakeFile
	if err := json.Unmarshal(bake, &f); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBakeFormat, err)
	}
	if f.BakeFormat != bakeFormat {
		return nil, fmt.Errorf("%w: bake_format %d, want %d", ErrBakeFormat, f.BakeFormat, bakeFormat)
	}
	return &f, nil
}

// build makes the Map of a decoded, verified product.
func build(f *bakeFile, scene Scene) (*Map, error) {
	m := &Map{scene: scene, typ: f.MapType, size: pt(f.Size.X, f.Size.Y)}
	if err := m.buildGrid(f); err != nil {
		return nil, err
	}
	if err := m.buildBlockers(f); err != nil {
		return nil, err
	}
	if err := m.buildSafeZones(f); err != nil {
		return nil, err
	}
	if err := m.buildSlowZones(f); err != nil {
		return nil, err
	}
	m.buildPoints(f)
	m.index = newIndex(m.size, m.blockers, m.edges)
	return m, nil
}

// verifyHashes recomputes content_hash over the product without that key
// and, when the source is given, source_hash over the parsed source
// (README §4.2, data/README.md §7).
func verifyHashes(bake, source []byte) error {
	doc, err := yamlx.Parse(bake)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBakeFormat, err)
	}
	tree, ok := doc.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: not a JSON object", ErrBakeFormat)
	}
	body := make(map[string]any, len(tree))
	for k, v := range tree {
		if k != "content_hash" {
			body[k] = v
		}
	}
	if got := gamedata.TreeHash(body); tree["content_hash"] != got {
		return fmt.Errorf("%w: map %v file says %v, content hashes to %s", ErrContentHash, tree["map_id"], tree["content_hash"], got)
	}
	if source == nil {
		return nil
	}
	src, err := yamlx.Parse(source)
	if err != nil {
		return fmt.Errorf("%w: map source: %v", ErrSourceHash, err)
	}
	if got := gamedata.TreeHash(src); tree["source_hash"] != got {
		return fmt.Errorf("%w: map %v bake says %v, map.yaml hashes to %s; re-bake (make maps)", ErrSourceHash, tree["map_id"], tree["source_hash"], got)
	}
	return nil
}

func (m *Map) buildGrid(f *bakeFile) error {
	g := f.Grid
	if g.CellMM <= 0 || g.Cols <= 0 || g.Rows <= 0 || int64(g.Cols)*g.CellMM != f.Size.X ||
		int64(g.Rows)*g.CellMM != f.Size.Y || len(g.Walkable) != g.Rows {
		return fmt.Errorf("%w: grid %dx%d of %d mm does not cover %dx%d mm", ErrBakeFormat, g.Cols, g.Rows, g.CellMM, f.Size.X, f.Size.Y)
	}
	m.grid = Grid{cols: g.Cols, rows: g.Rows, cellMM: g.CellMM, walk: make([]bool, g.Cols*g.Rows)}
	for r, row := range g.Walkable {
		if len(row) != g.Cols {
			return fmt.Errorf("%w: grid row %d has %d cells, want %d", ErrBakeFormat, r, len(row), g.Cols)
		}
		for c := 0; c < len(row); c++ {
			switch row[c] {
			case walkableCell:
				m.grid.walk[r*g.Cols+c] = true
			case blockedCell:
			default:
				return fmt.Errorf("%w: grid row %d has %q", ErrBakeFormat, r, row[c])
			}
		}
	}
	return nil
}

// buildBlockers rebuilds each polygon from its edge chain; edge i ends where
// edge i+1 starts and the last returns to the first (README §4.4).
func (m *Map) buildBlockers(f *bakeFile) error {
	for _, b := range f.Blockers {
		n := len(b.Edges)
		if n < 3 {
			return fmt.Errorf("%w: blocker %s has %d edges", ErrBakeFormat, b.ID, n)
		}
		blk := blocker{id: b.ID, polygon: make([]Point, n)}
		for i, e := range b.Edges {
			next := b.Edges[(i+1)%n]
			if e[2] != next[0] || e[3] != next[1] {
				return fmt.Errorf("%w: blocker %s edge %d does not meet edge %d", ErrBakeFormat, b.ID, i, (i+1)%n)
			}
			a, c := pt(e[0], e[1]), pt(e[2], e[3])
			blk.polygon[i] = a
			m.edges = append(m.edges, edge{a: a, b: c,
				min: pt(min(a.X, c.X), min(a.Y, c.Y)), max: pt(max(a.X, c.X), max(a.Y, c.Y))})
		}
		blk.min, blk.max = blk.polygon[0], blk.polygon[0]
		for _, p := range blk.polygon {
			blk.min = pt(min(blk.min.X, p.X), min(blk.min.Y, p.Y))
			blk.max = pt(max(blk.max.X, p.X), max(blk.max.Y, p.Y))
		}
		m.blockers = append(m.blockers, blk)
	}
	return nil
}

func (m *Map) buildSafeZones(f *bakeFile) error {
	for _, z := range f.SafeZones {
		s := safeShape{zone: SafeZone{ID: z.ID, ProjectileRule: z.ProjectileRule, SummonRule: z.SummonRule, NoticeKey: z.NoticeKey}}
		switch {
		case z.Circle != nil:
			s.circle, s.center, s.radius = true, pt(z.Circle.X, z.Circle.Y), z.Circle.R
		case len(z.Polygon) >= 3:
			for _, p := range z.Polygon {
				s.polygon = append(s.polygon, pt(p[0], p[1]))
			}
		default:
			return fmt.Errorf("%w: safe zone %s has neither a circle nor a polygon", ErrBakeFormat, z.ID)
		}
		m.safe = append(m.safe, s)
	}
	return nil
}

// buildSlowZones reads the server-judged slow areas (P2-A14; absent in
// bakes of maps without any).
func (m *Map) buildSlowZones(f *bakeFile) error {
	for _, z := range f.SlowZones {
		s := slowShape{zone: SlowZone{ID: z.ID, HazardID: z.HazardID}}
		switch {
		case z.Circle != nil:
			s.circle, s.center, s.radius = true, pt(z.Circle.X, z.Circle.Y), z.Circle.R
		case len(z.Polygon) >= 3:
			for _, p := range z.Polygon {
				s.polygon = append(s.polygon, pt(p[0], p[1]))
			}
		default:
			return fmt.Errorf("%w: slow zone %s has neither a circle nor a polygon", ErrBakeFormat, z.ID)
		}
		m.slow = append(m.slow, s)
	}
	return nil
}

func (m *Map) buildPoints(f *bakeFile) {
	spots := func(in []spotFile) []Spot {
		out := make([]Spot, len(in))
		for i, s := range in {
			out[i] = Spot{ID: s.ID, Center: pt(s.X, s.Y), RadiusMM: s.R, RotationDeg: s.RotationDeg, NameKey: s.NameKey}
		}
		return out
	}
	m.spawnPoints, m.respawnPoints = spots(f.SpawnPoints), spots(f.RespawnPoints)
	for _, c := range f.SpawnCircles {
		m.spawnCircles = append(m.spawnCircles, Circle{ID: c.ID, Center: pt(c.X, c.Y), RadiusMM: c.R, Enabled: c.Enabled})
	}
	for _, mk := range f.Markers {
		m.markers = append(m.markers, Marker{ID: mk.ID, Type: mk.Type, Center: pt(mk.X, mk.Y), RadiusMM: mk.R, Enabled: mk.Enabled,
			FacingMdeg: mk.FacingDeg % 360 * 1000})
	}
	for _, r := range f.Routes {
		if !r.Enabled {
			continue
		}
		rt := route{id: r.ID, pts: make([]Point, len(r.Points))}
		for i, p := range r.Points {
			rt.pts[i] = pt(p[0], p[1])
		}
		m.routes = append(m.routes, rt)
	}
}
