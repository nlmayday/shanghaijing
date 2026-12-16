package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

var _ move.Walls = (*mapdata.Map)(nil)

// WallsNear (wall slide): the edges near a box, each once. Next to w01's
// west cliff (blk_qh_1) the east-face edge (18.9, 79.4)–(19.9, 82.5) m of the
// irregular outline (layout v2, DEC-173) is among them; in open ground there
// are none.
func TestWallsNearW01WestCliff(t *testing.T) {
	m := w01(t)
	got := m.WallsNear(geom.Pt{X: 19_000, Y: 80_000}, geom.Pt{X: 22_000, Y: 81_000}, nil)
	face := geom.Seg{A: geom.Pt{X: 18_900, Y: 79_400}, B: geom.Pt{X: 19_900, Y: 82_500}}
	n := 0
	for _, s := range got {
		if s == face || s == (geom.Seg{A: face.B, B: face.A}) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("east face listed %d times in %v", n, got)
	}
	if open := m.WallsNear(geom.Pt{X: 100_000, Y: 100_000}, geom.Pt{X: 101_000, Y: 101_000}, nil); len(open) != 0 {
		t.Fatalf("open ground: %v", open)
	}
}
