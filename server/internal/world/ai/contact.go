package ai

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// Body floor (ISS-169, trial-play report): a monster that walks up to its
// target stops, and takes its slot on the ring, no closer than the two body
// radii. It only limits where the monster itself goes: a player who walks
// into a monster's body is not pushed away and the monster does not step
// back from it (that would let a player stand inside a monster and never
// be hit); inside its range it strikes where it stands.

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
