package geom

// slab is an edge's keep-out rectangle (see slide.go). The edge is stored
// with A before B (smaller x, then smaller y), so an edge and its reverse
// are the same slab; faces: 0 v = +W, 1 v = −W, 2 u = −W (the A end),
// 3 u = 1000·|e|² + W (the B end). Face i's value g_i is negative inside.
type slab struct {
	a   Pt    // A in µm
	e   Pt    // B − A in mm
	w   int64 // half width of the side faces, mm·µm
	cap int64 // reach of the end faces past A and B, mm·µm
	l2  int64 // 1000·|e|², mm·µm
	tol int64 // snap tolerance, mm·µm
}

func newSlab(s Seg) (slab, bool) {
	a, b := s.A, s.B
	if b.X < a.X || (b.X == a.X && b.Y < a.Y) {
		a, b = b, a
	}
	e := Sub(b, a)
	if e == (Pt{}) {
		return slab{}, false
	}
	m := max(absInt(e.X), absInt(e.Y))
	w := SlideSkin * m
	return slab{a: Pt{a.X * SlideUnit, a.Y * SlideUnit}, e: e, w: w, cap: w,
		l2: SlideUnit * Dot(e, e), tol: slideTol * m}, true
}

// less orders slabs by A then B (the tie-break between equal contacts).
func (s slab) less(o slab) bool {
	if s.a != o.a {
		return s.a.X < o.a.X || (s.a.X == o.a.X && s.a.Y < o.a.Y)
	}
	return s.e.X < o.e.X || (s.e.X == o.e.X && s.e.Y < o.e.Y)
}

// vu are v(x) and u(x).
func (s slab) vu(x Pt) (int64, int64) {
	d := Sub(x, s.a)
	return s.e.X*d.Y - s.e.Y*d.X, s.e.X*d.X + s.e.Y*d.Y
}

// g are the four face values at x, each snapped to 0 within tol.
func (s slab) g(x Pt) [4]int64 {
	v, u := s.vu(x)
	g := [4]int64{v - s.w, -v - s.w, -u - s.cap, u - s.l2 - s.cap}
	for i, gi := range g {
		if absInt(gi) <= s.tol {
			g[i] = 0
		}
	}
	return g
}

// fit narrows the side faces to the walker's own distance when it already
// stands inside the slab (all four values below 0 after snapping): it may
// move along the edge or away from it, never closer.
func (s slab) fit(x Pt) slab {
	g := s.g(x)
	if g[0] < 0 && g[1] < 0 && g[2] < 0 && g[3] < 0 {
		v, _ := s.vu(x)
		s.w = absInt(v)
	}
	return s
}

// grad is face i's gradient per µm.
func (s slab) grad(i int) Pt {
	switch i {
	case 0:
		return Pt{-s.e.Y, s.e.X}
	case 1:
		return Pt{s.e.Y, -s.e.X}
	case 2:
		return Pt{-s.e.X, -s.e.Y}
	}
	return s.e
}

// dg is how face i's value changes over displacement r.
func (s slab) dg(i int, r Pt) int64 { return Dot(s.grad(i), r) }

// contact is when p + t·r first enters the open slab, t = tf/slideQ in
// [0, 1), and through which face (Liang–Barsky; of equal times the lower
// face number). Values are snapped (g) after fit. A face whose value is
// ≥ 0 and does not decrease keeps the walker out for the whole step.
func (s slab) contact(p, r Pt) (int64, int, bool) {
	s = s.fit(p)
	g := s.g(p)
	lo, face, hi := int64(0), -1, slideQ
	for i, gi := range g {
		di := s.dg(i, r)
		switch {
		case di == 0:
			if gi >= 0 {
				return 0, 0, false
			}
		case di < 0:
			if gi < 0 {
				continue
			}
			if gi >= -di {
				return 0, 0, false // enters at or after the step's end
			}
			if t := mulDiv(gi, slideQ, -di); face < 0 || t > lo {
				lo, face = t, i
			}
		default:
			if gi >= 0 {
				return 0, 0, false
			}
			if -gi < di {
				hi = min(hi, mulDiv(-gi, slideQ, di))
			}
		}
	}
	if face < 0 || lo >= hi {
		return 0, 0, false
	}
	return lo, face, true
}

// touching reports whether x lies on face i (after fit and snapping: that
// value 0, the others ≤ 0).
func (s slab) touching(x Pt, i int) bool {
	g := s.fit(x).g(x)
	return g[i] == 0 && g[0] <= 0 && g[1] <= 0 && g[2] <= 0 && g[3] <= 0
}

// project is r's component along face i: along e for a side face, along
// (−e.y, e.x) for an end face. With f that direction, q = f·r, n2 = |f|²:
// the axis where |f| is larger (x on a tie) gets trunc(f·q / n2); the
// other is f_other·major / f_major rounded (ceil or floor) so the result
// never moves into face i (dg ≥ 0), exactly 0 when f lies on an axis.
func (s slab) project(r Pt, i int) Pt {
	f := s.e
	if i >= 2 {
		f = Pt{-s.e.Y, s.e.X}
	}
	q, n2, gr := Dot(f, r), Dot(f, f), s.grad(i)
	if absInt(f.X) >= absInt(f.Y) {
		x := q * f.X / n2
		return Pt{x, outward(f.Y*x, f.X, gr.Y)}
	}
	y := q * f.Y / n2
	return Pt{outward(f.X*y, f.Y, gr.X), y}
}

// outward is n/d rounded up when gs > 0, down when gs < 0, toward zero
// when gs == 0 (d ≠ 0).
func outward(n, d, gs int64) int64 {
	switch {
	case gs > 0:
		return -floorDiv(-n, d)
	case gs < 0:
		return floorDiv(n, d)
	}
	return n / d
}
