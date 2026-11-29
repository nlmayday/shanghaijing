package mapbake

import rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// The integer-millimetre predicates of data/maps/README.md §4.5 live in
// rules/geom (imported as rgeom, since geom is this package's map view),
// shared with the world runtime (world/mapdata).

// shapeContains reports whether p lies in the shape, boundary included.
func shapeContains(s Shape, p Pt) bool {
	if s.Circle != nil {
		return rgeom.InCircle(s.Circle.C, s.Circle.R, p)
	}
	return len(s.Polygon) >= 3 && rgeom.InsideOrOn(s.Polygon, p)
}

// geom answers the standable and blocked questions of README §4.5.
type geom struct {
	size     Pt
	blockers [][]Pt // counter-clockwise
	ids      []string
}

func newGeom(m *Map) *geom {
	g := &geom{size: m.Size}
	for _, b := range m.Blockers {
		if len(b.Polygon) < 3 {
			continue
		}
		g.blockers = append(g.blockers, rgeom.CCW(b.Polygon))
		g.ids = append(g.ids, b.ID)
	}
	return g
}

func (g *geom) inMap(p Pt) bool { return p.X >= 0 && p.Y >= 0 && p.X <= g.size.X && p.Y <= g.size.Y }

func (g *geom) standable(p Pt) bool {
	if !g.inMap(p) {
		return false
	}
	for _, poly := range g.blockers {
		if rgeom.InsideOrOn(poly, p) {
			return false
		}
	}
	return true
}

func (g *geom) blocked(a, b Pt) bool {
	if !g.standable(a) || !g.standable(b) {
		return true
	}
	for _, poly := range g.blockers {
		for i, c := range poly {
			if rgeom.SegmentsTouch(a, b, c, poly[(i+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}
