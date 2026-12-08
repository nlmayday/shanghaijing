package geom_test

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Wall slide by projection (总指挥 2026-12-08, option B): a direction step
// that runs into a blocker keeps its component along the wall it touched
// and drops the one into it. Positions are micrometres; blocker vertices
// and the map size are millimetres.

const skin = geom.SlideSkin

var bigMap = geom.Pt{X: 1_000_000, Y: 1_000_000}

// edges are a polygon's edges in order, the closing edge last.
func edges(polys ...[]geom.Pt) []geom.Seg {
	var out []geom.Seg
	for _, p := range polys {
		for i, a := range p {
			out = append(out, geom.Seg{A: a, B: p[(i+1)%len(p)]})
		}
	}
	return out
}

func box(x0, y0, x1, y1 int64) []geom.Pt {
	return []geom.Pt{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

func add(a, b geom.Pt) geom.Pt { return geom.Pt{X: a.X + b.X, Y: a.Y + b.Y} }

// frames walks n steps of step from from and returns every end point.
func frames(from, step geom.Pt, n int, size geom.Pt, walls []geom.Seg) []geom.Pt {
	out := make([]geom.Pt, n)
	p := from
	for i := range out {
		p = geom.Slide(p, add(p, step), size, walls)
		out[i] = p
	}
	return out
}

// clearance is the smallest distance (µm) from p to any wall.
func clearance(p geom.Pt, walls []geom.Seg) float64 {
	best := math.Inf(1)
	for _, w := range walls {
		ax, ay := float64(w.A.X*1000), float64(w.A.Y*1000)
		bx, by := float64(w.B.X*1000), float64(w.B.Y*1000)
		dx, dy := bx-ax, by-ay
		t := ((float64(p.X)-ax)*dx + (float64(p.Y)-ay)*dy) / (dx*dx + dy*dy)
		t = math.Max(0, math.Min(1, t))
		best = math.Min(best, math.Hypot(float64(p.X)-ax-t*dx, float64(p.Y)-ay-t*dy))
	}
	return best
}

func diag(sx, sy int64) geom.Pt { return geom.Pt{X: sx * 176_777, Y: sy * 176_777} }

func TestSlideAxisWallKeepsTangent(t *testing.T) {
	h := edges(box(0, 50_000, 1_000_000, 60_000))
	v := edges(box(50_000, 0, 60_000, 1_000_000))
	cases := []struct {
		name   string
		walls  []geom.Seg
		from   geom.Pt
		sx, sy int64
		alongX bool
	}{
		{"below NE", h, geom.Pt{X: 20_000_000, Y: 50_000_000 - skin}, 1, 1, true},
		{"below NW", h, geom.Pt{X: 20_000_000, Y: 50_000_000 - skin}, -1, 1, true},
		{"above SE", h, geom.Pt{X: 20_000_000, Y: 60_000_000 + skin}, 1, -1, true},
		{"above SW", h, geom.Pt{X: 20_000_000, Y: 60_000_000 + skin}, -1, -1, true},
		{"left NE", v, geom.Pt{X: 50_000_000 - skin, Y: 20_000_000}, 1, 1, false},
		{"left SE", v, geom.Pt{X: 50_000_000 - skin, Y: 20_000_000}, 1, -1, false},
		{"right NW", v, geom.Pt{X: 60_000_000 + skin, Y: 20_000_000}, -1, 1, false},
		{"right SW", v, geom.Pt{X: 60_000_000 + skin, Y: 20_000_000}, -1, -1, false},
	}
	for _, c := range cases {
		full := add(c.from, diag(c.sx, c.sy))
		want := geom.Pt{X: c.from.X, Y: full.Y}
		if c.alongX {
			want = geom.Pt{X: full.X, Y: c.from.Y}
		}
		if got := geom.Slide(c.from, full, bigMap, c.walls); got != want {
			t.Errorf("%s: %v, want %v", c.name, got, want)
		}
	}
}

// Reaching the wall uses the rest of the step at once along it.
func TestSlideApproachUsesRestOfStep(t *testing.T) {
	w := edges(box(0, 50_000, 1_000_000, 60_000))
	from := geom.Pt{X: 10_000_000, Y: 49_900_000}
	got := geom.Slide(from, add(from, diag(1, 1)), bigMap, w)
	if got.X != from.X+176_777 || got.Y > 50_000_000-skin || got.Y < 50_000_000-skin-2 {
		t.Fatalf("approach: %v, want x %d and y just at the skin %d", got, from.X+176_777, 50_000_000-skin)
	}
}

func TestSlideHeadOnStops(t *testing.T) {
	w := edges(box(0, 50_000, 1_000_000, 60_000))
	from := geom.Pt{X: 10_000_000, Y: 50_000_000 - skin}
	if got := geom.Slide(from, add(from, geom.Pt{Y: 250_000}), bigMap, w); got != from {
		t.Fatalf("head-on: %v, want to stay at %v", got, from)
	}
	along := add(from, geom.Pt{X: -250_000})
	if got := geom.Slide(from, along, bigMap, w); got != along {
		t.Fatalf("parallel on the skin: %v, want %v", got, along)
	}
}

// Slanted walls at 30°, 45° and 60°: the step's component along the wall
// is kept (to a few µm), nothing goes into the wall, the skin holds.
func TestSlideSlantedWalls(t *testing.T) {
	for _, dir := range [][2]int64{{86_603, 50_000}, {100_000, 100_000}, {50_000, 86_603}} {
		ex, ey := float64(dir[0]), float64(dir[1])
		l := math.Hypot(ex, ey)
		ux, uy := ex/l, ey/l
		nx, ny := uy, -ux // the open side: below-right of the wall
		w := edges([]geom.Pt{{X: 0, Y: 0}, {X: dir[0] * 4, Y: dir[1] * 4}, {X: 0, Y: dir[1] * 4}})
		h := float64(skin) * math.Max(ex, ey) / l
		mid := [2]float64{ex * 2000, ey * 2000} // µm, mid-wall
		from := geom.Pt{X: int64(math.Round(mid[0] + nx*(h+2))), Y: int64(math.Round(mid[1] + ny*(h+2)))}
		for _, inc := range []float64{-60, -30, 0, 30, 60} {
			a := math.Atan2(-ny, -nx) + inc*math.Pi/180
			sx, sy := 250_000*math.Cos(a), 250_000*math.Sin(a)
			step := geom.Pt{X: int64(math.Round(sx)), Y: int64(math.Round(sy))}
			got := geom.Slide(from, add(from, step), bigMap, w)
			dx, dy := float64(got.X-from.X), float64(got.Y-from.Y)
			tan, wantTan := dx*ux+dy*uy, float64(step.X)*ux+float64(step.Y)*uy
			if math.Abs(tan-wantTan) > 4 || math.Abs(dx*nx+dy*ny) > 4 || clearance(got, w) < float64(skin)/math.Sqrt2-4 {
				t.Errorf("wall %v incidence %v°: moved %v,%v (along %.0f, want %.0f), clearance %.0f",
					dir, inc, dx, dy, tan, wantTan, clearance(got, w))
			}
		}
	}
}

func TestSlideInnerCornersStopWithoutJitter(t *testing.T) {
	cases := []struct {
		name  string
		walls []geom.Seg
		from  geom.Pt
		step  geom.Pt
		want  *geom.Pt
	}{
		{"right angle", edges(box(0, 50_000, 60_000, 60_000), box(50_000, 0, 60_000, 60_000)),
			geom.Pt{X: 45_000_000, Y: 46_000_000}, diag(1, 1), &geom.Pt{X: 50_000_000 - skin, Y: 50_000_000 - skin}},
		// The wall above and a wall rising at 60° to the right: a 60° wedge.
		{"acute", edges(box(0, 50_000, 100_000, 60_000), []geom.Pt{{X: 50_000, Y: 50_000}, {X: 30_000, Y: 15_359}, {X: 100_000, Y: 0}}),
			geom.Pt{X: 40_000_000, Y: 45_000_000}, geom.Pt{X: 250_000}, nil},
	}
	for _, c := range cases {
		ps := frames(c.from, c.step, 200, bigMap, c.walls)
		end := ps[len(ps)-1]
		for _, p := range ps[len(ps)-20:] {
			if p != end {
				t.Fatalf("%s: still moving at the end: %v then %v", c.name, p, end)
			}
		}
		if c.want != nil && (abs(end.X-c.want.X) > 2 || abs(end.Y-c.want.Y) > 2) {
			t.Errorf("%s: stopped at %v, want %v", c.name, end, *c.want)
		}
		if clearance(end, c.walls) < float64(skin)/math.Sqrt2-4 {
			t.Errorf("%s: stopped %v inside the skin", c.name, end)
		}
	}
}

// An obtuse inner bend (135°) is not a trap: the slide goes on along the
// second wall.
func TestSlideObtuseBendContinues(t *testing.T) {
	w := edges([]geom.Pt{{X: 0, Y: 50_000}, {X: 50_000, Y: 50_000}, {X: 100_000, Y: 0}, {X: 100_000, Y: 100_000}, {X: 0, Y: 100_000}})
	ps := frames(geom.Pt{X: 40_000_000, Y: 50_000_000 - skin}, geom.Pt{X: 250_000}, 200, bigMap, w)
	if end := ps[len(ps)-1]; end.X < 60_000_000 || end.Y > 40_000_000 {
		t.Fatalf("obtuse bend: ended at %v, want well along the second wall", end)
	}
}

// Convex corner: sliding along the underside past the end, the walk goes
// diagonal again instead of hanging on the vertex.
func TestSlideRoundsConvexCorner(t *testing.T) {
	w := edges(box(0, 50_000, 50_000, 60_000))
	ps := frames(geom.Pt{X: 45_000_000, Y: 50_000_000 - skin}, diag(1, 1), 100, bigMap, w)
	if end := ps[len(ps)-1]; end.Y < 60_000_000 || end.X < 50_000_000+skin {
		t.Fatalf("convex corner: ended at %v, want round the corner and above it", end)
	}
	for _, p := range ps {
		if clearance(p, w) < float64(skin)/math.Sqrt2-4 {
			t.Fatalf("convex corner: %v inside the skin", p)
		}
	}
}

// The map boundary is a wall like any other.
func TestSlideMapBoundary(t *testing.T) {
	size := geom.Pt{X: 100_000, Y: 100_000}
	ps := frames(geom.Pt{X: 3_000_000, Y: 50_000_000}, diag(-1, 1), 40, size, nil)
	// The contact time is floored, so the walker stops up to 2 µm short.
	if end := ps[len(ps)-1]; end.X < skin || end.X > skin+2 || end.Y < 50_000_000+39*176_777 {
		t.Fatalf("west edge: ended at %v, want x %d sliding north", end, skin)
	}
	end := frames(geom.Pt{X: 3_000_000, Y: 3_000_000}, diag(-1, -1), 40, size, nil)[39]
	if end.X < skin || end.X > skin+2 || end.Y < skin || end.Y > skin+2 {
		t.Fatalf("south-west corner: ended at %v", end)
	}
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
