package ai

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Body floor (ISS-169, trial-play report): a chasing monster never strikes
// or takes a slot closer to its target than the two body radii. A monster
// stops at its cast range, which is the floor or farther in the data; the
// floor matters for monsters that were walked into and for the slot ring.

// contactMargin keeps a monster that steps out of an overlap clear of the
// floor despite rounding: a unit of length, not a tunable.
const contactMargin num.Millimetres = 10

// floor is the least strike distance for a skill of cast range rng, 0 when
// there is none: no body radii configured, or a range so short that the
// cast (which measures centre to centre) would no longer reach from there.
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

// clearGoal is where a monster whose body overlaps its target's goes: the
// point on the line from the target through the monster at the floor
// distance. false when the monster is not inside the floor.
func (b *Brain) clearGoal(e, tgt *entity.Entity, rng num.Millimetres) (geom.Pt, bool) {
	f := int64(b.floor(rng))
	if f == 0 {
		return geom.Pt{}, false
	}
	c := tgt.Move.Pos()
	v := geom.Sub(e.Move.Pos(), c)
	d2 := geom.Dot(v, v)
	lim := int64(b.rules.Contact)
	if d2 >= lim*lim {
		return geom.Pt{}, false
	}
	if d2 == 0 { // exactly on the target: step out east
		return geom.Pt{X: c.X + f, Y: c.Y}, true
	}
	d := math.Sqrt(float64(d2))
	return geom.Pt{X: c.X + int64(math.Ceil(float64(v.X)*float64(f)/d)), Y: c.Y + int64(math.Ceil(float64(v.Y)*float64(f)/d))}, true
}
