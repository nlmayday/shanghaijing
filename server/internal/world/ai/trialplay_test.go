package ai_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Trial play on build a3ae9dbe: a fox stood 0.7 m from a standing
// character although stops and slots keep the two body radii (1 m). The
// floor held where monsters stop; it did not hold on the way to a slot: a
// monster walking to a slot on the far side of the target cut straight
// across the target's body.

// nearestToPlayer runs ticks and returns the least distance (mm²) of any
// monster to the player at any tick.
func nearestToPlayer(g *spreadRig, ticks int) int64 {
	near := int64(1 << 62)
	for range ticks {
		g.tick()
		for _, m := range g.mobs {
			near = min(near, geom.Dist2(m.Move.Pos(), g.pl.Move.Pos()))
		}
	}
	return near
}

// Monsters crowding a standing player never come closer than the two body
// radii, neither where they stop nor on the way to their slots.
func TestSpreadWalkToSlotKeepsBodiesApartTrialPlay(t *testing.T) {
	for _, n := range []int{3, 5, 8} {
		g := newSpreadRig(t, spreadRules, flat{}, cluster(n))
		if near, lim := nearestToPlayer(g, 200), int64(contactMin)*int64(contactMin); near < lim {
			t.Errorf("%d chasers: a monster came within %d mm² of the player, floor %d mm (%d mm²)", n, near, contactMin, lim)
		}
	}
}
