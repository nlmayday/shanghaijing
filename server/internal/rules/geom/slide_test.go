package geom_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Wall slide (总指挥 2026-12-08, user feedback): the server walks a
// direction step with the client predictor's rule (web/src/world/predict/
// step.ts walkDirection). Positions here are micrometres (unit 1000); the
// map is asked in whole millimetres, the boundary blocking.

const um = 1000

// boxes is a map of axis-aligned blocker boxes (millimetres), each given by
// its south-west and north-east corners.
type boxes [][2]geom.Pt

func (b boxes) polys() [][]geom.Pt {
	out := make([][]geom.Pt, 0, len(b))
	for _, r := range b {
		lo, hi := r[0], r[1]
		out = append(out, []geom.Pt{lo, {X: hi.X, Y: lo.Y}, hi, {X: lo.X, Y: hi.Y}})
	}
	return out
}

func (b boxes) standable(p geom.Pt) bool {
	for _, poly := range b.polys() {
		if geom.InsideOrOn(poly, p) {
			return false
		}
	}
	return true
}

// blocked is the client's isSegmentBlocked: an end not standable, or the
// segment touching a blocker edge.
func (b boxes) blocked(a, c geom.Pt) bool {
	if !b.standable(a) || !b.standable(c) {
		return true
	}
	for _, poly := range b.polys() {
		for i, p := range poly {
			if geom.SegmentsTouch(a, c, p, poly[(i+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}

// diag is a 250 mm step along one of the four diagonals, in micrometres.
func diag(sx, sy int64) geom.Pt { return geom.Pt{X: sx * 176_777, Y: sy * 176_777} }

func add(a, b geom.Pt) geom.Pt { return geom.Pt{X: a.X + b.X, Y: a.Y + b.Y} }

func TestSlideAlongStraightWall(t *testing.T) {
	horizontal := boxes{{{X: 0, Y: 50_000}, {X: 1_000_000, Y: 60_000}}}
	vertical := boxes{{{X: 50_000, Y: 0}, {X: 60_000, Y: 1_000_000}}}
	cases := []struct {
		name   string
		walls  boxes
		from   geom.Pt
		sx, sy int64
		alongX bool
	}{
		{"horizontal below NE", horizontal, geom.Pt{X: 20_000_000, Y: 49_999_400}, 1, 1, true},
		{"horizontal below NW", horizontal, geom.Pt{X: 20_000_000, Y: 49_999_400}, -1, 1, true},
		{"horizontal above SE", horizontal, geom.Pt{X: 20_000_000, Y: 60_000_600}, 1, -1, true},
		{"horizontal above SW", horizontal, geom.Pt{X: 20_000_000, Y: 60_000_600}, -1, -1, true},
		{"vertical left NE", vertical, geom.Pt{X: 49_999_400, Y: 20_000_000}, 1, 1, false},
		{"vertical left SE", vertical, geom.Pt{X: 49_999_400, Y: 20_000_000}, 1, -1, false},
		{"vertical right NW", vertical, geom.Pt{X: 60_000_600, Y: 20_000_000}, -1, 1, false},
		{"vertical right SW", vertical, geom.Pt{X: 60_000_600, Y: 20_000_000}, -1, -1, false},
	}
	for _, c := range cases {
		full := add(c.from, diag(c.sx, c.sy))
		want := geom.Pt{X: c.from.X, Y: full.Y}
		if c.alongX {
			want = geom.Pt{X: full.X, Y: c.from.Y}
		}
		got, kind := geom.Slide(c.from, full, um, c.walls.blocked)
		if got != want || kind != geom.SlideAxis {
			t.Errorf("%s: slid to %v (%d), want %v along the wall", c.name, got, kind, want)
		}
	}
}

func TestSlideStopsInInnerCorner(t *testing.T) {
	corner := boxes{{{X: 0, Y: 50_000}, {X: 60_000, Y: 60_000}}, {{X: 50_000, Y: 0}, {X: 60_000, Y: 60_000}}}
	from := geom.Pt{X: 49_999_400, Y: 49_999_400}
	got, kind := geom.Slide(from, add(from, diag(1, 1)), um, corner.blocked)
	if got != from || kind != geom.SlideStuck {
		t.Fatalf("inner corner: moved to %v (%d), want to stay at %v", got, kind, from)
	}
}

func TestSlideReachesWallFirst(t *testing.T) {
	wall := boxes{{{X: 0, Y: 50_000}, {X: 1_000_000, Y: 60_000}}}
	from := geom.Pt{X: 10_000_000, Y: 49_900_000}
	got, kind := geom.Slide(from, add(from, diag(1, 1)), um, wall.blocked)
	if kind != geom.SlideReach || got.Y >= 49_999_500 || got.Y < 49_998_000 || got.X-from.X != got.Y-from.Y {
		t.Fatalf("approach: %v (%d), want the farthest clear point on the diagonal below 50 m", got, kind)
	}
}

// Outer corner: sliding along a wall's underside past its end, the next
// step is clear and goes diagonal again (x is tried before y, as the
// client does).
func TestSlideRoundsOuterCorner(t *testing.T) {
	wall := boxes{{{X: 0, Y: 50_000}, {X: 50_000, Y: 60_000}}}
	from := geom.Pt{X: 49_950_000, Y: 49_999_400}
	mid, kind := geom.Slide(from, add(from, diag(1, 1)), um, wall.blocked)
	if want := (geom.Pt{X: from.X + 176_777, Y: from.Y}); mid != want || kind != geom.SlideAxis {
		t.Fatalf("at the corner: %v (%d), want %v", mid, kind, want)
	}
	end, kind := geom.Slide(mid, add(mid, diag(1, 1)), um, wall.blocked)
	if end != add(mid, diag(1, 1)) || kind != geom.SlideFull {
		t.Fatalf("past the corner: %v (%d), want the full diagonal", end, kind)
	}
}

// Unit 1 (whole millimetres) and a clear step: the step itself.
func TestSlideClearStep(t *testing.T) {
	from, full := geom.Pt{X: 100, Y: 100}, geom.Pt{X: 300, Y: 250}
	if got, kind := geom.Slide(from, full, 1, boxes{}.blocked); got != full || kind != geom.SlideFull {
		t.Fatalf("clear: %v (%d)", got, kind)
	}
}
