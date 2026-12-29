package mapbake

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Format versions and grid cell of data/maps/README.md §4.
const (
	bakeFormat   = 1
	cellMM       = 500
	probeMM      = 250
	defaultZoom  = 1
	walkableCell = '.'
	blockedCell  = '#'
)

// grid is the 0.5 m walkability bitmap (README §4.3), row 0 at the south.
type grid struct {
	cols, rows int
	walk       []bool // r*cols + c
}

func newGrid(m *Map, g *geom) *grid {
	gr := &grid{cols: int(m.Size.X / cellMM), rows: int(m.Size.Y / cellMM)}
	gr.walk = make([]bool, gr.cols*gr.rows)
	for r := 0; r < gr.rows; r++ {
		for c := 0; c < gr.cols; c++ {
			gr.walk[r*gr.cols+c] = g.standable(cellCentre(c, r))
		}
	}
	return gr
}

func cellCentre(c, r int) Pt {
	return pt(int64(c)*cellMM+cellMM/2, int64(r)*cellMM+cellMM/2)
}

func (gr *grid) rowStrings() []any {
	out := make([]any, gr.rows)
	row := make([]byte, gr.cols)
	for r := 0; r < gr.rows; r++ {
		for c := 0; c < gr.cols; c++ {
			row[c] = blockedCell
			if gr.walk[r*gr.cols+c] {
				row[c] = walkableCell
			}
		}
		out[r] = string(row)
	}
	return out
}

// Product is the canonical map.bake.json of README §4, one trailing newline.
func Product(m *Map) []byte { return product(&layout{m: m}) }

func product(l *layout) []byte {
	m := l.m
	_, gr := l.geomGrid()
	zoom := m.CameraZoom
	if zoom == nil {
		zoom = int64(defaultZoom)
	}
	tree := map[string]any{
		"bake_format":     int64(bakeFormat),
		"map_id":          m.ID,
		"navmesh_version": m.NavmeshVersion,
		"source_hash":     m.SourceHash,
		"size_mm":         map[string]any{"x_mm": m.Size.X, "y_mm": m.Size.Y},
		"grid": map[string]any{"cell_mm": int64(cellMM), "cols": int64(gr.cols), "rows": int64(gr.rows),
			"walkable": gr.rowStrings()},
		"blockers":       blockersTree(m),
		"camera_zoom":    zoom,
		"camera_zones":   zonesTree(m),
		"safe_zones":     safeZonesTree(m),
		"spawn_points":   spotsTree(m.SpawnPoints),
		"respawn_points": spotsTree(m.RespawnPoints),
		"spawn_circles":  spawnCirclesTree(m),
		"routes":         routesTree(m),
		"markers":        markersTree(m),
	}
	if m.Type != "" { // untyped maps keep their hashes
		tree["map_type"] = m.Type
	}
	if m.Ground != nil { // absent layer, absent key: existing hashes stay
		tree["ground"] = groundTree(m.Ground)
	}
	if len(m.SlowZones) > 0 { // likewise: maps without slow zones keep their hashes (ISS-224③)
		tree["slow_zones"] = slowZonesTree(m)
	}
	if len(m.Props) > 0 { // likewise: maps without props keep their hashes
		tree["props"] = propsTree(m.Props)
	}
	tree["content_hash"] = gamedata.TreeHash(tree)
	return append(gamedata.CanonicalJSON(tree), '\n')
}

func ptTree(p Pt) any { return []any{p.X, p.Y} }

func polyTree(poly []Pt) []any {
	out := make([]any, len(poly))
	for i, p := range rgeom.CCW(poly) {
		out[i] = ptTree(p)
	}
	return out
}

func circleTree(c Circle) map[string]any {
	return map[string]any{"x_mm": c.C.X, "y_mm": c.C.Y, "radius_mm": c.R}
}

// shapeInto writes circle_mm or polygon_mm.
func shapeInto(o map[string]any, s Shape) map[string]any {
	if s.Circle != nil {
		o["circle_mm"] = circleTree(*s.Circle)
	} else {
		o["polygon_mm"] = polyTree(s.Polygon)
	}
	return o
}

func blockersTree(m *Map) []any {
	out := make([]any, 0, len(m.Blockers))
	for _, b := range m.Blockers {
		poly := rgeom.CCW(b.Polygon)
		edges := make([]any, len(poly))
		lo, hi := poly[0], poly[0]
		for i, a := range poly {
			c := poly[(i+1)%len(poly)]
			edges[i] = []any{a.X, a.Y, c.X, c.Y}
			lo = pt(min(lo.X, a.X), min(lo.Y, a.Y))
			hi = pt(max(hi.X, a.X), max(hi.Y, a.Y))
		}
		out = append(out, map[string]any{"id": b.ID, "bbox_mm": []any{lo.X, lo.Y, hi.X, hi.Y}, "edges_mm": edges})
	}
	return out
}

func zonesTree(m *Map) []any {
	out := make([]any, 0, len(m.CameraZones))
	for _, z := range m.CameraZones {
		out = append(out, shapeInto(map[string]any{"id": z.ID, "zoom": z.Zoom}, z.Shape))
	}
	return out
}

// groundTree is the ground layer as written (DEC-2026-149); only the client
// reads it, so it never enters the grid or the edge table.
func groundTree(g *Ground) map[string]any {
	areas := make([]any, 0, len(g.Areas))
	for _, a := range g.Areas {
		areas = append(areas, map[string]any{"material": a.Material, "polygon_mm": polyTree(a.Polygon)})
	}
	paths := make([]any, 0, len(g.Paths))
	for _, pa := range g.Paths {
		pts := make([]any, len(pa.Points))
		for i, p := range pa.Points {
			pts[i] = ptTree(p)
		}
		paths = append(paths, map[string]any{"material": pa.Material, "width_mm": pa.Width, "points_mm": pts})
	}
	return map[string]any{"default": g.Default, "areas": areas, "paths": paths}
}

func safeZonesTree(m *Map) []any {
	out := make([]any, 0, len(m.SafeZones))
	for _, z := range m.SafeZones {
		out = append(out, shapeInto(map[string]any{"id": z.ID, "projectile_rule": z.ProjectileRule,
			"summon_rule": z.SummonRule, "enter_exit_notice_key": z.NoticeKey}, z.Shape))
	}
	return out
}

// slowZonesTree is the server-judged slow areas (P2-A14 深泽区): id,
// hazard_id and the shape.
func slowZonesTree(m *Map) []any {
	out := make([]any, 0, len(m.SlowZones))
	for _, z := range m.SlowZones {
		out = append(out, shapeInto(map[string]any{"id": z.ID, "hazard_id": z.HazardID}, z.Shape))
	}
	return out
}

func spotsTree(spots []Spot) []any {
	out := make([]any, 0, len(spots))
	for _, s := range spots {
		o := circleTree(s.Circle)
		o["id"], o["rotation_deg"] = s.ID, s.RotationDeg
		if s.NameKey != "" {
			o["name_key"] = s.NameKey
		}
		out = append(out, o)
	}
	return out
}

func spawnCirclesTree(m *Map) []any {
	out := make([]any, 0, len(m.SpawnCircles))
	for _, s := range m.SpawnCircles {
		o := circleTree(s.Circle)
		o["id"], o["enabled"] = s.ID, s.Enabled
		if s.DevOnly {
			o["dev_only"] = true
		}
		out = append(out, o)
	}
	return out
}

func routesTree(m *Map) []any {
	out := make([]any, 0, len(m.Routes))
	for _, r := range m.Routes {
		pts := make([]any, len(r.Points))
		for i, p := range r.Points {
			pts[i] = ptTree(p)
		}
		out = append(out, map[string]any{"id": r.ID, "route_type": r.Type, "enabled": r.Enabled, "points_mm": pts})
	}
	return out
}

func markersTree(m *Map) []any {
	out := make([]any, 0, len(m.Markers))
	for _, mk := range m.Markers {
		o := circleTree(mk.Circle)
		o["id"], o["marker_type"], o["enabled"] = mk.ID, mk.Type, mk.Enabled
		if mk.ArtID != "" {
			o["art_id"] = mk.ArtID
		}
		if mk.FacingDeg != nil {
			o["facing_deg"] = *mk.FacingDeg
		}
		out = append(out, o)
	}
	return out
}
