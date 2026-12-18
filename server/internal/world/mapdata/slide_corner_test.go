package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// The frontend's diag-drift repro on the real w01 bake (build a08f5439):
// slide south-west along the west cliff's east face (key S), turn at any
// moment into the cliff or on along it; no tick ends inside a blocker.
// The slide used to ask WallsNear only for the box of the straight step,
// missed the edge below the inner corner (18.9, 79.4) m and walked into
// the cliff.
func TestW01SlideRoundWestCliffCornerStaysOutside(t *testing.T) {
	m := w01(t)
	const speed = 4500
	for k := 0; k < 60; k++ {
		for _, turn := range []uint32{180_000, 200_000, 160_000, 225_000} {
			mv := move.NewMover(geom.Pt{X: 19_800, Y: 82_000}, 0, 0)
			mv.Direction(1, 225_000, move.Free)
			at := num.Millis(0)
			for i := 0; i < k+40; i++ {
				if i == k {
					mv.Direction(2, turn, move.Free)
				}
				at += 50
				mv.Step(at, speed, m, move.Free)
				if !m.Standable(mv.Pos()) {
					t.Fatalf("turn %d after %d ticks: tick %d at %v, not standable", turn, k, i, mv.Pos())
				}
			}
		}
	}
}
