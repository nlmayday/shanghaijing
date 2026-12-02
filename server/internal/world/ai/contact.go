package ai

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Body floor (ISS-169, trial-play report): a monster that walks up to its
// target stops, and takes its slot on the ring, no closer than the two body
// radii. It only limits where the monster itself goes: a player who walks
// into a monster's body is not pushed away and the monster does not step
// back from it (that would let a player stand inside a monster and never
// be hit); inside its range it strikes where it stands. The floor also
// holds on the way to a slot (trial play on a3ae9dbe: a fox crossed a
// standing character's body, 0.7 m, to reach the far side of the ring): a
// walk whose straight line would pass inside the body radii goes round the
// target over the ring, one slot step at a time.

// contactMargin keeps the ring clear of the floor despite rounding: a unit
// of length, not a tunable.
const contactMargin num.Millimetres = 10

// floor is the least distance for a skill of cast range rng, 0 when there
// is none: no body radii configured, or a range so short that the cast
// (which measures centre to centre) would no longer reach from there.
func (b *Brain) floor(rng num.Millimetres) num.Millimetres {
	f := b.rules.Contact + contactMargin
	if b.rules.Contact <= 0 || rng <= 0 || rng < f {
		return 0
	}
	return f
}

// ringRadius is the slot ring radius for a skill of range rng: the
// configured share of the range, raised to the body floor, never beyond
// the range itself.
func (b *Brain) ringRadius(rng num.Millimetres) int64 {
	ring := int64(rng) * int64(b.rules.Spread.Ring) / 10000
	if f := int64(b.floor(rng)); ring < f {
		ring = f
	}
	return ring
}

// via is the next point of e's walk to its slot p round tgt: p itself when
// the straight line keeps the body radii from the target (or there is no
// floor), otherwise the ring point one slot step from e's bearing towards
// its slot, so the monster goes round the target and not across it.
func (b *Brain) via(e, tgt *entity.Entity, p geom.Pt, rng num.Millimetres) geom.Pt {
	c, at := tgt.Move.Pos(), e.Move.Pos()
	if b.floor(rng) == 0 || clearOf(c, at, p, int64(b.rules.Contact)) {
		return p
	}
	n := len(b.slots)
	from := geom.Sub(at, c)
	cur := 0
	for i, d := range b.slots {
		if geom.Dot(from, d) > geom.Dot(from, b.slots[cur]) {
			cur = i
		}
	}
	ahead := (int(e.Mob.Slot) - 1 - cur + n) % n
	if ahead == 0 {
		return p
	}
	next := (cur + 1) % n
	if ahead > n/2 {
		next = (cur - 1 + n) % n
	}
	q := slotAt(c, b.slots[next], b.ringRadius(rng))
	if !b.standable(c, q) {
		return p
	}
	return q
}

// clearOf reports whether segment ab stays at least r from c. Inside a
// skill's range the vectors are a few metres, so the products stay far
// below int64 limits; longer ones go through geom's exact check.
func clearOf(c, a, b geom.Pt, r int64) bool {
	v, w := geom.Sub(b, a), geom.Sub(c, a)
	l, t := geom.Dot(v, v), geom.Dot(w, v)
	switch {
	case l == 0 || t <= 0:
		return geom.Dot(w, w) >= r*r
	case t >= l:
		return geom.Dist2(c, b) >= r*r
	case l > 1<<31 || geom.Dot(w, w) > 1<<31 || r > 1<<15:
		return geom.SegDistAtLeast(c, a, b, r)
	}
	return geom.Dot(w, w)*l-t*t >= r*r*l
}
