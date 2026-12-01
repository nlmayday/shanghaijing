package ai

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Spread (follow-up of P1-A14, ISS-173): monsters chasing one target would
// stop on the same spot at the edge of their range. A monster that is inside
// its range and has another chaser of the same target closer than
// Spread.Min takes a slot on a ring round the target and strikes from
// there; one that is alone (or not crowded) strikes where it stands, as
// before. No randomness: a slot is the free standable one best facing the
// monster's own bearing from the target, ties to the lowest index, and it is
// kept until the target changes.

// dirScale is the fixed-point scale of slot unit vectors.
const dirScale = 1 << 16

// slotDirs are n unit vectors evenly round the circle, the first pointing
// east. They are computed once per brain and rounded to integers, so the
// per-tick work is integer only.
func slotDirs(n int) []geom.Pt {
	dirs := make([]geom.Pt, n)
	for i := range dirs {
		a := 2 * math.Pi * float64(i) / float64(n)
		dirs[i] = geom.Pt{X: int64(math.Round(math.Cos(a) * dirScale)), Y: int64(math.Round(math.Sin(a) * dirScale))}
	}
	return dirs
}

// crowded reports another chaser of tgt within Spread.Min of e.
func (b *Brain) crowded(h Host, e, tgt *entity.Entity) bool {
	lim := int64(b.rules.Spread.Min)
	for _, o := range h.All() {
		if o != e && o.Kind == entity.Monster && o.Alive && o.Mob.State == entity.MobChase && o.Mob.Target == tgt.ID &&
			geom.Dist2(o.Move.Pos(), e.Move.Pos()) < lim*lim {
			return true
		}
	}
	return false
}

// slotPoint is e's slot position round tgt, claiming a slot when e has
// none for this target; false when no slot is standable (e then strikes
// where it stands).
func (b *Brain) slotPoint(h Host, e, tgt *entity.Entity, rng num.Millimetres) (geom.Pt, bool) {
	m := &e.Mob
	ring := int64(rng) * int64(b.rules.Spread.Ring) / 10000
	if m.Slot == 0 || m.SlotTarget != tgt.ID {
		m.Slot, m.SlotTarget = 0, tgt.ID
		var taken uint64
		for _, o := range h.All() {
			if o != e && o.Kind == entity.Monster && o.Alive && o.Mob.Slot != 0 && o.Mob.SlotTarget == tgt.ID && o.Mob.State == entity.MobChase {
				taken |= 1 << (o.Mob.Slot - 1)
			}
		}
		from := geom.Sub(e.Move.Pos(), tgt.Move.Pos())
		best, bestDot := -1, int64(0)
		for i, d := range b.slots {
			if taken&(1<<i) != 0 || !b.standable(tgt.Move.Pos(), slotAt(tgt.Move.Pos(), d, ring)) {
				continue
			}
			if dot := geom.Dot(from, d); best < 0 || dot > bestDot {
				best, bestDot = i, dot
			}
		}
		if best < 0 {
			return geom.Pt{}, false
		}
		m.Slot = uint8(best + 1)
	}
	p := slotAt(tgt.Move.Pos(), b.slots[m.Slot-1], ring)
	if !b.standable(tgt.Move.Pos(), p) {
		m.Slot = 0 // the target moved so that the slot is now unusable
		return geom.Pt{}, false
	}
	return p, true
}

func slotAt(centre, dir geom.Pt, ring int64) geom.Pt {
	return geom.Pt{X: centre.X + dir.X*ring/dirScale, Y: centre.Y + dir.Y*ring/dirScale}
}

// standable: p can be stood on and the target sees it (no wall between).
func (b *Brain) standable(centre, p geom.Pt) bool {
	return b.terr.Standable(p) && !b.terr.SegmentBlocked(centre, p)
}
