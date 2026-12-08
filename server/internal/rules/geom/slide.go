package geom

// Wall slide by projection (总指挥 2026-12-08, option B; the client
// predictor implements the same rule, test vectors in
// testdata/slide_vectors.json). Positions are micrometres (µm), blocker
// edges and the map size whole millimetres (mm). Integers only.
//
// Every edge (blocker edges and the four map borders) keeps the walker out
// of its slab, an open rectangle around the edge: e = B − A (mm),
// M = max(|e.x|, |e.y|), W = SlideSkin·M, and for a point X (µm)
//
//	v(X) = e.x·(X.y − 1000·A.y) − e.y·(X.x − 1000·A.x)
//	u(X) = e.x·(X.x − 1000·A.x) + e.y·(X.y − 1000·A.y)
//
// the slab is −W < v < W and −W < u < 1000·|e|² + W: at least
// SlideSkin/√2 µm (SlideSkin on axis-aligned edges) around the edge and
// past its ends, so a walker's position rounded to whole millimetres is
// always standable and the step between two of them always clear.
//
// One step from → to (Slide):
//
//  1. The first slab the remaining displacement R enters (slab.contact)
//     stops it there; none: the walker goes the whole way.
//  2. The walker moves to the contact; the rest of R is projected on the
//     face it touched (project): along the edge for a side face, across
//     it for an end face. The projection is used in the same step.
//  3. If the projection moves into a face touched earlier in this step that
//     the walker still touches, it is an inner corner: stop.
//  4. At most SlideMaxContacts contacts in one step; at the last one the
//     walker stops at the contact.
type Seg struct{ A, B Pt }

const (
	// SlideUnit is micrometres per millimetre.
	SlideUnit = 1000
	// SlideSkin scales the keep-out distance (see above), in µm. Geometry,
	// not a gameplay value: it only has to beat the 0.71 mm a position
	// moves when rounded to whole millimetres.
	SlideSkin = 1500
	// SlideMaxContacts bounds the contacts handled in one step.
	SlideMaxContacts = 4
	// slideQ is the fixed-point scale of a contact's time on the step.
	slideQ = int64(1) << 30
	// slideTol is the snap tolerance per unit of M: a face value within
	// slideTol·M of 0 counts as on the face (rounding never moves a
	// walker more than 1 µm per axis, |Δv| ≤ 2M).
	slideTol = 4
)

// hit is a face touched earlier in the step.
type hit struct {
	s    slab
	face int
}

// Slide is one direction-walk step from `from` toward `to` (µm) on a map
// of size size (mm) with blocker edges walls (mm). The step is at most
// 20 m long. Extra edges far from the step change nothing.
func Slide(from, to, size Pt, walls []Seg) Pt {
	p, r := from, Sub(to, from)
	var hits [SlideMaxContacts]hit
	for n := 0; r != (Pt{}); n++ {
		s, tf, face, ok := firstContact(p, r, size, walls)
		if !ok {
			return Pt{X: p.X + r.X, Y: p.Y + r.Y}
		}
		step := Pt{X: r.X * tf / slideQ, Y: r.Y * tf / slideQ}
		p, r = Pt{X: p.X + step.X, Y: p.Y + step.Y}, Sub(r, step)
		if n == SlideMaxContacts-1 {
			return p
		}
		rt := s.project(r, face)
		for _, h := range hits[:n] {
			if h.s.touching(p, h.face) && h.s.dg(h.face, rt) < 0 {
				return p
			}
		}
		hits[n], r = hit{s: s, face: face}, rt
	}
	return p
}

// borders are the map's four edges.
func borders(size Pt) [4]Seg {
	return [4]Seg{
		{Pt{0, 0}, Pt{size.X, 0}}, {Pt{size.X, 0}, size},
		{Pt{0, size.Y}, size}, {Pt{0, 0}, Pt{0, size.Y}},
	}
}

// firstContact is the earliest slab contact of p + t·r, t in [0, 1): the
// smallest time; equal times go to the smaller edge (slab.less).
func firstContact(p, r, size Pt, walls []Seg) (slab, int64, int, bool) {
	var best slab
	bt, bf, found := int64(0), 0, false
	try := func(e Seg) {
		s, ok := newSlab(e)
		if !ok {
			return
		}
		t, f, ok := s.contact(p, r)
		if ok && (!found || t < bt || (t == bt && s.less(best))) {
			best, bt, bf, found = s, t, f, true
		}
	}
	for _, e := range walls {
		try(e)
	}
	for _, e := range borders(size) {
		try(e)
	}
	return best, bt, bf, found
}
