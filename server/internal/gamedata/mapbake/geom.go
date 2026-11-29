package mapbake

import "math/big"

// Integer-millimetre geometry of data/maps/README.md §4.5. Cross products
// stay within int64 (coordinates are at most about 220 000 mm); squared
// distances that multiply two squares go through math/big.

func sub(a, b Pt) Pt         { return Pt{a.X - b.X, a.Y - b.Y} }
func cross(o, a, b Pt) int64 { return (a.X-o.X)*(b.Y-o.Y) - (a.Y-o.Y)*(b.X-o.X) }
func dot(a, b Pt) int64      { return a.X*b.X + a.Y*b.Y }
func dist2(a, b Pt) int64    { d := sub(a, b); return dot(d, d) }

func sign(v int64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func inBox(p, a, b Pt) bool {
	return min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y && p.Y <= max(a.Y, b.Y)
}

func onSegment(p, a, b Pt) bool { return cross(a, b, p) == 0 && inBox(p, a, b) }

// area2 is twice the signed area; positive for counter-clockwise.
func area2(poly []Pt) int64 {
	var s int64
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		s += a.X*b.Y - b.X*a.Y
	}
	return s
}

// ccw returns the polygon counter-clockwise: a clockwise one keeps its first
// vertex and reverses the rest (README §4.2).
func ccw(poly []Pt) []Pt {
	out := append([]Pt(nil), poly...)
	if area2(poly) < 0 {
		for i, j := 1, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// segmentsTouch reports whether closed segments ab and cd share a point.
func segmentsTouch(a, b, c, d Pt) bool {
	d1, d2 := sign(cross(c, d, a)), sign(cross(c, d, b))
	d3, d4 := sign(cross(a, b, c)), sign(cross(a, b, d))
	if d1*d2 < 0 && d3*d4 < 0 {
		return true
	}
	return (d1 == 0 && inBox(a, c, d)) || (d2 == 0 && inBox(b, c, d)) ||
		(d3 == 0 && inBox(c, a, b)) || (d4 == 0 && inBox(d, a, b))
}

// insideOrOn is the even-odd rule of README §4.5 with the boundary counted
// as inside.
func insideOrOn(poly []Pt, p Pt) bool {
	in := false
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if onSegment(p, a, b) {
			return true
		}
		if (a.Y > p.Y) != (b.Y > p.Y) {
			lhs := (p.X - a.X) * (b.Y - a.Y)
			rhs := (p.Y - a.Y) * (b.X - a.X)
			if (b.Y > a.Y && lhs < rhs) || (b.Y <= a.Y && lhs > rhs) {
				in = !in
			}
		}
	}
	return in
}

// segDistAtLeast reports whether point p is at least r from segment ab.
func segDistAtLeast(p, a, b Pt, r int64) bool {
	v, w := sub(b, a), sub(p, a)
	l, t := dot(v, v), dot(w, v)
	switch {
	case l == 0 || t <= 0:
		return dot(w, w) >= r*r
	case t >= l:
		return dist2(p, b) >= r*r
	}
	// d² = (|w|²·l − t²) / l ≥ r²  ⇔  |w|²·l − t² ≥ r²·l
	lhs := new(big.Int).Mul(big.NewInt(dot(w, w)), big.NewInt(l))
	lhs.Sub(lhs, new(big.Int).Mul(big.NewInt(t), big.NewInt(t)))
	rhs := new(big.Int).Mul(big.NewInt(r*r), big.NewInt(l))
	return lhs.Cmp(rhs) >= 0
}

// segSegDistAtLeast reports whether segments ab and cd are at least r apart.
func segSegDistAtLeast(a, b, c, d Pt, r int64) bool {
	if segmentsTouch(a, b, c, d) {
		return r <= 0
	}
	return segDistAtLeast(a, c, d, r) && segDistAtLeast(b, c, d, r) &&
		segDistAtLeast(c, a, b, r) && segDistAtLeast(d, a, b, r)
}

// polyDistAtLeast reports whether point p is outside the polygon and at
// least r from its boundary.
func polyDistAtLeast(poly []Pt, p Pt, r int64) bool {
	if insideOrOn(poly, p) {
		return false
	}
	for i, a := range poly {
		if !segDistAtLeast(p, a, poly[(i+1)%len(poly)], r) {
			return false
		}
	}
	return true
}

// shapeContains reports whether p lies in the shape, boundary included.
func shapeContains(s Shape, p Pt) bool {
	if s.Circle != nil {
		return dist2(p, s.Circle.C) <= s.Circle.R*s.Circle.R
	}
	return len(s.Polygon) >= 3 && insideOrOn(s.Polygon, p)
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
		g.blockers = append(g.blockers, ccw(b.Polygon))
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
		if insideOrOn(poly, p) {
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
			if segmentsTouch(a, b, c, poly[(i+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}
