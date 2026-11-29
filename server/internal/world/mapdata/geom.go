package mapdata

// Integer-millimetre predicates of data/maps/README.md §4.5. Coordinates
// stay below about 220 000 mm, so every cross product fits in int64.
//
// These mirror the baker's private predicates (gamedata/mapbake/geom.go);
// TestW01ProbesMatchBaker and TestSampleProbesMatch hold the two to the same
// answers on every probe. Moving one shared copy to a common package is
// requested from the D line (docs/tasks/P1/D.md, 他方请求).

func cross(o, a, b Point) int64 { return (a.X-o.X)*(b.Y-o.Y) - (a.Y-o.Y)*(b.X-o.X) }

func dist2(a, b Point) int64 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx + dy*dy
}

func sign(v int64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func inBox(p, a, b Point) bool {
	return min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y && p.Y <= max(a.Y, b.Y)
}

func onSegment(p, a, b Point) bool { return cross(a, b, p) == 0 && inBox(p, a, b) }

// segmentsTouch reports whether closed segments ab and cd share a point:
// crossing, touching a vertex, collinear overlap and an end on the other
// segment all count (README §4.5: the boundary blocks).
func segmentsTouch(a, b, c, d Point) bool {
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
func insideOrOn(poly []Point, p Point) bool {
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
