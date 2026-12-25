package geom

import "math/bits"

// NearPolyline reports whether p lies within r of the polyline pts
// (boundary included): a rare monster's patrol route zone (03_content/10
// §5.1 路线外 25 m). It agrees with SegDistAtLeast and allocates nothing:
// the products of two squares go through 128-bit unsigned arithmetic. A
// single point is a circle; an empty polyline is near nothing.
func NearPolyline(p Pt, pts []Pt, r int64) bool {
	switch len(pts) {
	case 0:
		return false
	case 1:
		return Dist2(p, pts[0]) <= r*r
	}
	for i := 1; i < len(pts); i++ {
		if segWithin(p, pts[i-1], pts[i], r) {
			return true
		}
	}
	return false
}

// segWithin: p is at most r from segment ab.
func segWithin(p, a, b Pt, r int64) bool {
	v, w := Sub(b, a), Sub(p, a)
	l, t := Dot(v, v), Dot(w, v)
	switch {
	case l == 0 || t <= 0:
		return Dot(w, w) <= r*r
	case t >= l:
		return Dist2(p, b) <= r*r
	}
	// d² = (|w|²·l − t²) / l ≤ r²  ⇔  |w|²·l ≤ t² + r²·l (all terms ≥ 0)
	ah, al := bits.Mul64(uint64(Dot(w, w)), uint64(l))
	th, tl := bits.Mul64(uint64(t), uint64(t))
	ch, cl := bits.Mul64(uint64(r*r), uint64(l))
	sl, carry := bits.Add64(tl, cl, 0)
	sh, _ := bits.Add64(th, ch, carry)
	return ah < sh || (ah == sh && al <= sl)
}
