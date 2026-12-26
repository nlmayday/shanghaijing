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
	boxes    []bbox // bounding box of blockers[i]
	ids      []string
}

// bbox is an axis-aligned bounding box, edges included. A point outside a
// blocker's box is neither inside nor on it, and a segment whose box misses
// it touches none of its edges, so standable and blocked skip that blocker
// without changing any answer. The grid has about 200 000 cells and a formal
// map several hundred blockers once props are folded in.
type bbox struct{ lo, hi Pt }

func boundingBox(poly []Pt) bbox {
	b := bbox{lo: poly[0], hi: poly[0]}
	for _, p := range poly[1:] {
		b.lo.X, b.lo.Y = min(b.lo.X, p.X), min(b.lo.Y, p.Y)
		b.hi.X, b.hi.Y = max(b.hi.X, p.X), max(b.hi.Y, p.Y)
	}
	return b
}

func (b bbox) has(p Pt) bool {
	return p.X >= b.lo.X && p.X <= b.hi.X && p.Y >= b.lo.Y && p.Y <= b.hi.Y
}

// meetsSegment reports whether the box overlaps the bounding box of pq.
func (b bbox) meetsSegment(p, q Pt) bool {
	return max(p.X, q.X) >= b.lo.X && min(p.X, q.X) <= b.hi.X &&
		max(p.Y, q.Y) >= b.lo.Y && min(p.Y, q.Y) <= b.hi.Y
}

func newGeom(m *Map) *geom {
	g := &geom{size: m.Size}
	for _, b := range m.Blockers {
		if len(b.Polygon) < 3 {
			continue
		}
		g.blockers = append(g.blockers, rgeom.CCW(b.Polygon))
		g.boxes = append(g.boxes, boundingBox(b.Polygon))
		g.ids = append(g.ids, b.ID)
	}
	return g
}

func (g *geom) inMap(p Pt) bool { return p.X >= 0 && p.Y >= 0 && p.X <= g.size.X && p.Y <= g.size.Y }

func (g *geom) standable(p Pt) bool {
	if !g.inMap(p) {
		return false
	}
	for i, poly := range g.blockers {
		if g.boxes[i].has(p) && rgeom.InsideOrOn(poly, p) {
			return false
		}
	}
	return true
}

func (g *geom) blocked(a, b Pt) bool {
	if !g.standable(a) || !g.standable(b) {
		return true
	}
	for k, poly := range g.blockers {
		if !g.boxes[k].meetsSegment(a, b) {
			continue
		}
		for i, c := range poly {
			if rgeom.SegmentsTouch(a, b, c, poly[(i+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}
