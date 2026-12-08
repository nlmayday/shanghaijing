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
	total   uint64 // marks ever added since the last reset
}

func newTrail(capacity int) trail { return trail{ring: make([]mark, max(capacity, 2))} }

func (t *trail) add(p geom.Pt, at num.Millis) {
	t.ring[t.head] = mark{p: p, at: at}
	t.head = (t.head + 1) % len(t.ring)
	t.n = min(t.n+1, len(t.ring))
	t.total++
}

func (t *trail) reset() { t.head, t.n, t.total = 0, 0, 0 }

// last is the latest mark.
func (t *trail) last() mark { return t.ring[(t.head+len(t.ring)-1)%len(t.ring)] }

// lastIndex is the running index of the latest mark.
func (t *trail) lastIndex() uint64 { return t.total - 1 }

// nearest is the point of the path closest to p and its squared distance.
func (t *trail) nearest(p geom.Pt) (geom.Pt, int64) {
	end := t.last()
	best, bd := end.p, geom.Dist2(end.p, p)
	first := (t.head - t.n + len(t.ring)) % len(t.ring)
	a := t.ring[first]
	for k := 1; k < t.n; k++ {
		b := t.ring[(first+k)%len(t.ring)]
		if q, d, _ := onSegment(p, a, b); d < bd {
			best, bd = q, d
		}
		a = b
	}
	return best, bd
}

// latestFrom is the server time of the point closest to p on the path from
// the mark with running index from on (all marks when it has left the
// ring); of equally close points the latest wins, so a stretch the
// authority stood still on gives the end of the standstill.
func (t *trail) latestFrom(p geom.Pt, from uint64) num.Millis {
	skip := 0
	if oldest := t.total - uint64(t.n); from > oldest {
		skip = int(min(from-oldest, uint64(t.n-1)))
	}
	first := (t.head - t.n + skip + len(t.ring)) % len(t.ring)
	a := t.ring[first]
	bd, at := geom.Dist2(a.p, p), a.at
	for k := skip + 1; k < t.n; k++ {
		b := t.ring[(first+k-skip)%len(t.ring)]
		if _, d, qa := onSegment(p, a, b); d <= bd {
			bd, at = d, qa
		}
		a = b
	}
	return at
}

// onSegment is the point of segment ab closest to p, its squared distance
// and the server time there, interpolated between a's and b's (b's when
// the authority stood still from a to b).
func onSegment(p geom.Pt, a, b mark) (geom.Pt, int64, num.Millis) {
	q, along, den := closestOnSegment(p, a.p, b.p)
	at := b.at
	if den > 0 {
		at = a.at + num.Millis(roundDiv(int64(b.at-a.at)*along, den))
	}
	return q, geom.Dist2(q, p), at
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
