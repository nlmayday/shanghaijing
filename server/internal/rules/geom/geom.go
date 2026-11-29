// Package geom is the integer-millimetre geometry of data/maps/README.md
// §4.5, shared by the map baker (gamedata/mapbake) and the world runtime
// (world/mapdata) so both answer every standing and stepping question
// identically. Pure: no IO, no global state, deterministic.
//
// Cross products stay within int64 (coordinates are at most about
// 220 000 mm); squared distances that multiply two squares go through
// math/big.
package geom

import "math/big"

// Pt is a point in integer millimetres, x east, y north.
type Pt struct{ X, Y int64 }

// Sub is a - b.
func Sub(a, b Pt) Pt { return Pt{a.X - b.X, a.Y - b.Y} }

// Cross is the cross product of oa and ob; positive when b is left of oa.
func Cross(o, a, b Pt) int64 { return (a.X-o.X)*(b.Y-o.Y) - (a.Y-o.Y)*(b.X-o.X) }

// Dot is the dot product of a and b taken as vectors.
func Dot(a, b Pt) int64 { return a.X*b.X + a.Y*b.Y }

// Dist2 is the squared distance between a and b.
func Dist2(a, b Pt) int64 { d := Sub(a, b); return Dot(d, d) }

func sign(v int64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// InBox reports whether p lies in the closed bounding box of a and b.
func InBox(p, a, b Pt) bool {
	return min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y && p.Y <= max(a.Y, b.Y)
}

// OnSegment reports whether p lies on the closed segment ab.
func OnSegment(p, a, b Pt) bool { return Cross(a, b, p) == 0 && InBox(p, a, b) }

// Area2 is twice the signed area; positive for counter-clockwise.
func Area2(poly []Pt) int64 {
	var s int64
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		s += a.X*b.Y - b.X*a.Y
	}
	return s
}

// CCW returns the polygon counter-clockwise as a new slice: a clockwise one
// keeps its first vertex and reverses the rest (README §4.2).
func CCW(poly []Pt) []Pt {
	out := append([]Pt(nil), poly...)
	if Area2(poly) < 0 {
		for i, j := 1, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// SegmentsTouch reports whether closed segments ab and cd share a point:
// crossing, touching a vertex, collinear overlap and an end on the other
// segment all count (README §4.5: the boundary blocks).
func SegmentsTouch(a, b, c, d Pt) bool {
	d1, d2 := sign(Cross(c, d, a)), sign(Cross(c, d, b))
	d3, d4 := sign(Cross(a, b, c)), sign(Cross(a, b, d))
	if d1*d2 < 0 && d3*d4 < 0 {
		return true
	}
	return (d1 == 0 && InBox(a, c, d)) || (d2 == 0 && InBox(b, c, d)) ||
		(d3 == 0 && InBox(c, a, b)) || (d4 == 0 && InBox(d, a, b))
}

// InsideOrOn is the even-odd rule of README §4.5 with the boundary counted
// as inside. The polygon's orientation does not matter.
func InsideOrOn(poly []Pt, p Pt) bool {
	in := false
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if OnSegment(p, a, b) {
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

// InCircle reports whether p lies in the circle of centre c and radius r,
// boundary included (safe zones, README §4.5).
func InCircle(c Pt, r int64, p Pt) bool { return Dist2(p, c) <= r*r }

// SegDistAtLeast reports whether point p is at least r from segment ab.
func SegDistAtLeast(p, a, b Pt, r int64) bool {
	v, w := Sub(b, a), Sub(p, a)
	l, t := Dot(v, v), Dot(w, v)
	switch {
	case l == 0 || t <= 0:
		return Dot(w, w) >= r*r
	case t >= l:
		return Dist2(p, b) >= r*r
	}
	// d² = (|w|²·l − t²) / l ≥ r²  ⇔  |w|²·l − t² ≥ r²·l
	lhs := new(big.Int).Mul(big.NewInt(Dot(w, w)), big.NewInt(l))
	lhs.Sub(lhs, new(big.Int).Mul(big.NewInt(t), big.NewInt(t)))
	rhs := new(big.Int).Mul(big.NewInt(r*r), big.NewInt(l))
	return lhs.Cmp(rhs) >= 0
}

// SegSegDistAtLeast reports whether segments ab and cd are at least r apart.
func SegSegDistAtLeast(a, b, c, d Pt, r int64) bool {
	if SegmentsTouch(a, b, c, d) {
		return r <= 0
	}
	return SegDistAtLeast(a, c, d, r) && SegDistAtLeast(b, c, d, r) &&
		SegDistAtLeast(c, a, b, r) && SegDistAtLeast(d, a, b, r)
}

// PolyDistAtLeast reports whether point p is outside the polygon and at
// least r from its boundary.
func PolyDistAtLeast(poly []Pt, p Pt, r int64) bool {
	if InsideOrOn(poly, p) {
		return false
	}
	for i, a := range poly {
		if !SegDistAtLeast(p, a, poly[(i+1)%len(poly)], r) {
			return false
		}
	}
	return true
}
