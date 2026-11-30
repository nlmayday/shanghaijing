package move

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// mark is one authoritative position and the server time it held.
type mark struct {
	p  geom.Pt
	at num.Millis
}

// trail is a player's recent authoritative path: the marks joined in the
// order recorded, in a fixed ring (no allocation after newTrail).
type trail struct {
	ring    []mark
	head, n int
}

func newTrail(capacity int) trail { return trail{ring: make([]mark, max(capacity, 2))} }

func (t *trail) add(p geom.Pt, at num.Millis) {
	t.ring[t.head] = mark{p: p, at: at}
	t.head = (t.head + 1) % len(t.ring)
	t.n = min(t.n+1, len(t.ring))
}

func (t *trail) reset() { t.head, t.n = 0, 0 }

// last is the latest mark.
func (t *trail) last() mark { return t.ring[(t.head+len(t.ring)-1)%len(t.ring)] }

// nearest is the point of the path closest to p, its squared distance and
// the server time the authority was there (interpolated along a segment).
func (t *trail) nearest(p geom.Pt) (geom.Pt, int64, num.Millis) {
	end := t.last()
	best, bd, at := end.p, geom.Dist2(end.p, p), end.at
	first := (t.head - t.n + len(t.ring)) % len(t.ring)
	a := t.ring[first]
	for k := 1; k < t.n; k++ {
		b := t.ring[(first+k)%len(t.ring)]
		q, along, den := closestOnSegment(p, a.p, b.p)
		if d := geom.Dist2(q, p); d < bd {
			best, bd = q, d
			at = a.at
			if den > 0 {
				at += num.Millis(roundDiv(int64(b.at-a.at)*along, den))
			}
		}
		a = b
	}
	return best, bd, at
}

// closestOnSegment is the point of segment ab closest to p, each axis
// rounded to the millimetre, with its position along ab as num/den.
func closestOnSegment(p, a, b geom.Pt) (geom.Pt, int64, int64) {
	d := geom.Sub(b, a)
	den := geom.Dot(d, d)
	n := geom.Dot(geom.Sub(p, a), d)
	switch {
	case den == 0 || n <= 0:
		return a, 0, den
	case n >= den:
		return b, den, den
	}
	return geom.Pt{X: a.X + roundDiv(d.X*n, den), Y: a.Y + roundDiv(d.Y*n, den)}, n, den
}

// ceilSqrt is the length whose square is d2, rounded up to the millimetre.
func ceilSqrt(d2 int64) int64 {
	d := isqrtFloor(d2)
	if d*d < d2 {
		d++
	}
	return d
}
