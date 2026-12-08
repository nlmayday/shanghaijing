package move_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// walls is a map of axis-aligned blocker boxes judged like the baked map
// (data/maps/README.md §4.5): the boundary blocks.
type walls [][2]geom.Pt

func (w walls) Size() geom.Pt { return geom.Pt{X: 2_000_000, Y: 2_000_000} }

func (w walls) poly(i int) []geom.Pt {
	lo, hi := w[i][0], w[i][1]
	return []geom.Pt{lo, {X: hi.X, Y: lo.Y}, hi, {X: lo.X, Y: hi.Y}}
}

func (w walls) Standable(p geom.Pt) bool {
	for i := range w {
		if geom.InsideOrOn(w.poly(i), p) {
			return false
		}
	}
	return true
}

func (w walls) SegmentBlocked(a, b geom.Pt) bool {
	if !w.Standable(a) || !w.Standable(b) {
		return true
	}
	for i := range w {
		poly := w.poly(i)
		for k, p := range poly {
			if geom.SegmentsTouch(a, b, p, poly[(k+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}

func walk(m *move.Mover, ms int64, terr move.Terrain) {
	for at := int64(tickMs); at <= ms; at += tickMs {
		m.Step(num.Millis(at), 5000, terr, move.Free)
	}
}

// Wall slide (总指挥 2026-12-08): a diagonal walk into a straight wall keeps
// its along-wall component and drops the one into the wall.
func TestDirectionSlidesAlongWall(t *testing.T) {
	horizontal := walls{{{X: 0, Y: 50_000}, {X: 1_000_000, Y: 60_000}}}
	vertical := walls{{{X: 50_000, Y: 0}, {X: 60_000, Y: 1_000_000}}}
	cases := []struct {
		name  string
		terr  walls
		start geom.Pt
		angle uint32
		want  geom.Pt // after 2 s: 1 m to the wall, the rest along it
	}{
		{"below NE", horizontal, geom.Pt{X: 200_000, Y: 49_000}, 45_000, geom.Pt{X: 207_071, Y: 49_999}},
		{"below NW", horizontal, geom.Pt{X: 200_000, Y: 49_000}, 135_000, geom.Pt{X: 192_929, Y: 49_999}},
		{"above SE", horizontal, geom.Pt{X: 200_000, Y: 61_000}, 315_000, geom.Pt{X: 207_071, Y: 60_001}},
		{"above SW", horizontal, geom.Pt{X: 200_000, Y: 61_000}, 225_000, geom.Pt{X: 192_929, Y: 60_001}},
		{"left NE", vertical, geom.Pt{X: 49_000, Y: 200_000}, 45_000, geom.Pt{X: 49_999, Y: 207_071}},
		{"left SE", vertical, geom.Pt{X: 49_000, Y: 200_000}, 315_000, geom.Pt{X: 49_999, Y: 192_929}},
		{"right NW", vertical, geom.Pt{X: 61_000, Y: 200_000}, 135_000, geom.Pt{X: 60_001, Y: 207_071}},
		{"right SW", vertical, geom.Pt{X: 61_000, Y: 200_000}, 225_000, geom.Pt{X: 60_001, Y: 192_929}},
	}
	for _, c := range cases {
		m := move.NewMover(c.start, 0, 0)
		m.Direction(1, c.angle, move.Free)
		walk(&m, 2000, c.terr)
		p := m.Pos()
		if !m.Moving() || abs(p.X-c.want.X) > 2 || abs(p.Y-c.want.Y) > 2 {
			t.Errorf("%s: at %v moving %v, want about %v still walking", c.name, p, m.Moving(), c.want)
		}
	}
}

// The slide runs on the world loop's hot path: no allocation.
func TestSlideStepDoesNotAllocate(t *testing.T) {
	wall := walls{{{X: 0, Y: 50_000}, {X: 1_000_000, Y: 60_000}}}
	m := move.NewMover(geom.Pt{X: 200_000, Y: 49_990}, 0, 0)
	m.Direction(1, 45_000, move.Free)
	var terr move.Terrain = wall
	at := num.Millis(0)
	allocs := testing.AllocsPerRun(200, func() {
		at += tickMs
		m.Step(at, 5000, terr, move.Free)
	})
	if allocs != 0 || !m.Moving() {
		t.Fatalf("%v allocations per sliding step (moving %v)", allocs, m.Moving())
	}
}

// Wall slide: in an inner corner both axes are blocked and the walk stops.
// The axis slide is all or nothing (step.ts: no bisection along the wall),
// so the stop is within one step (a 50 ms tick, 177 mm on the x axis at
// 45°) short of the side wall.
func TestDirectionStopsInInnerCorner(t *testing.T) {
	corner := walls{{{X: 0, Y: 50_000}, {X: 60_000, Y: 60_000}}, {{X: 50_000, Y: 0}, {X: 60_000, Y: 60_000}}}
	m := move.NewMover(geom.Pt{X: 48_000, Y: 48_500}, 0, 0)
	m.Direction(1, 45_000, move.Free)
	walk(&m, 3000, corner)
	if p := m.Pos(); m.Moving() || p.Y != 49_999 || p.X > 49_999 || p.X < 49_999-177 {
		t.Fatalf("inner corner: at %v moving %v, want stopped under the wall within a step of x 49999", p, m.Moving())
	}
}
