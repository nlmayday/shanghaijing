package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// clearFn adapts a predicate to mapdata.Clearer.
type clearFn func(p geom.Pt) bool

func (f clearFn) Clear(p geom.Pt, _ int64) bool { return f(p) }

func TestNearestClear(t *testing.T) {
	o := geom.Pt{X: 50_000, Y: 50_000}
	cases := []struct {
		name string
		f    clearFn
		want geom.Pt
		ok   bool
	}{
		{"already clear", func(geom.Pt) bool { return true }, o, true},
		{"nothing clear", func(geom.Pt) bool { return false }, geom.Pt{}, false},
		// Clear only from 750 mm east: the nearest lattice point is 800 mm east
		// on the axis, not a ring-8 corner.
		{"east half-plane", func(p geom.Pt) bool { return p.X >= o.X+750 }, geom.Pt{X: o.X + 800, Y: o.Y}, true},
		// Clear only 2.5 m or more away: many lattice points are exactly
		// 2.5 m off; the inner ring wins a tie, then ring order (south side
		// from the west), so (-1.5 m, -2 m) on ring 20 beats (0, -2.5 m).
		{"ring tie", func(p geom.Pt) bool { return geom.Dist2(p, o) >= 2_500*2_500 }, geom.Pt{X: o.X - 1_500, Y: o.Y - 2_000}, true},
		// Beyond the reach nothing is found.
		{"past the reach", func(p geom.Pt) bool { return p.X >= o.X+mapdata.SnapReachMM+100 }, geom.Pt{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := mapdata.NearestClear(c.f, o, 500)
			if ok != c.ok || (ok && got != c.want) {
				t.Errorf("NearestClear = %v %v, want %v %v", got, ok, c.want, c.ok)
			}
		})
	}
}

// Map.Clear on the sample bake: a standable point right beside a blocker
// is not clear for a body, one far from all blockers is.
func TestMapClearNeedsTheRadius(t *testing.T) {
	m := w01(t)
	var near, far geom.Pt
	found := false
	sz := m.Size()
	for x := int64(1_000); x < sz.X && !found; x += 1_000 {
		for y := int64(1_000); y < sz.Y; y += 1_000 {
			p := geom.Pt{X: x, Y: y}
			if !m.Standable(p) {
				continue
			}
			if walls := m.WallsNear(geom.Pt{X: x - 300, Y: y - 300}, geom.Pt{X: x + 300, Y: y + 300}, nil); len(walls) > 0 &&
				!geom.SegDistAtLeast(p, walls[0].A, walls[0].B, 300) {
				near, found = p, true
				break
			}
		}
	}
	if !found {
		t.Fatal("no standable point within 300 mm of a wall on w01")
	}
	if m.Clear(near, 500) {
		t.Errorf("%v is within 300 mm of a wall yet clear for 500 mm", near)
	}
	if !m.Clear(near, 0) {
		t.Errorf("%v standable but not clear for radius 0", near)
	}
	far = m.SpawnPoints()[0].Center
	if !m.Clear(far, 500) {
		t.Errorf("spawn point %v not clear for 500 mm", far)
	}
}
