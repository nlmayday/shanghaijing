package main

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// wallTerrain blocks every segment that crosses the vertical wall x = 10 m
// for y in [0, 20 m].
type wallTerrain struct{}

func (wallTerrain) SegmentBlocked(a, b geom.Pt) bool {
	return geom.SegmentsTouch(a, b, geom.Pt{X: 10000, Y: 0}, geom.Pt{X: 10000, Y: 20000})
}

func pts(xy ...int64) []geom.Pt {
	out := make([]geom.Pt, 0, len(xy)/2)
	for i := 0; i+1 < len(xy); i += 2 {
		out = append(out, geom.Pt{X: xy[i], Y: xy[i+1]})
	}
	return out
}

// Straightening skips middle points only when the whole shortcut is clear
// (same rule as web/src/world/predict/path-simplify.ts), then collinear
// points within eps are dropped; the end point always stays.
func TestSimplifyPath(t *testing.T) {
	from := geom.Pt{X: 0, Y: 25000}
	// Open ground: everything collapses to the end point.
	got := simplifyPath(wallTerrain{}, from, pts(5000, 25000, 10000, 26000, 20000, 25000), 10)
	if want := pts(20000, 25000); !reflect.DeepEqual(got, want) {
		t.Fatalf("open ground: got %v, want %v", got, want)
	}
	// Around the wall end: the corner point must stay.
	from = geom.Pt{X: 0, Y: 10000}
	got = simplifyPath(wallTerrain{}, from, pts(5000, 15000, 9000, 21000, 11000, 21000, 15000, 15000, 20000, 10000), 10)
	if len(got) < 2 || got[len(got)-1] != (geom.Pt{X: 20000, Y: 10000}) {
		t.Fatalf("around wall: got %v", got)
	}
	prev := from
	for _, p := range got {
		if (wallTerrain{}).SegmentBlocked(prev, p) {
			t.Fatalf("simplified path %v crosses the wall at %v→%v", got, prev, p)
		}
		prev = p
	}
	// Collinear: a point on the straight line between neighbours is dropped
	// even if straightening kept it (here: blocked shortcut is not the case,
	// the middle point is exactly on the line).
	got = dropCollinear(geom.Pt{}, pts(1000, 5, 2000, 0, 2000, 3000), 10)
	if want := pts(2000, 0, 2000, 3000); !reflect.DeepEqual(got, want) {
		t.Fatalf("collinear: got %v, want %v", got, want)
	}
}

// Segmenting follows DEC-2026-129: at most max points per intent; 0 means
// no limit.
func TestSegments(t *testing.T) {
	p := pts(1, 1, 2, 2, 3, 3, 4, 4, 5, 5)
	got := segments(p, 2)
	if len(got) != 3 || len(got[0]) != 2 || len(got[2]) != 1 || got[2][0] != (geom.Pt{X: 5, Y: 5}) {
		t.Fatalf("segments(5 pts, 2) = %v", got)
	}
	if got := segments(p, 0); len(got) != 1 || len(got[0]) != 5 {
		t.Fatalf("segments(5 pts, 0) = %v", got)
	}
	if got := segments(nil, 4); len(got) != 0 {
		t.Fatalf("segments(nil) = %v", got)
	}
}

// walkAlong returns where a walker is after dist mm along the polyline, and
// whether it reached the end; coordinates round to the nearest mm.
func TestWalkAlong(t *testing.T) {
	from := geom.Pt{X: 0, Y: 0}
	path := pts(3000, 0, 3000, 4000)
	cases := []struct {
		dist int64
		want geom.Pt
		done bool
	}{
		{0, geom.Pt{X: 0, Y: 0}, false},
		{1500, geom.Pt{X: 1500, Y: 0}, false},
		{3000, geom.Pt{X: 3000, Y: 0}, false},
		{5000, geom.Pt{X: 3000, Y: 2000}, false},
		{7000, geom.Pt{X: 3000, Y: 4000}, true},
		{9000, geom.Pt{X: 3000, Y: 4000}, true},
	}
	for _, c := range cases {
		got, done := walkAlong(from, path, c.dist)
		if got != c.want || done != c.done {
			t.Errorf("walkAlong(%d) = %v,%v want %v,%v", c.dist, got, done, c.want, c.done)
		}
	}
}

// Facing from one point to another in millidegrees, 0 = +x, CCW.
func TestFacing(t *testing.T) {
	for _, c := range []struct {
		to   geom.Pt
		want uint32
	}{{geom.Pt{X: 10, Y: 0}, 0}, {geom.Pt{X: 0, Y: 10}, 90000}, {geom.Pt{X: -10, Y: 0}, 180000}, {geom.Pt{X: 0, Y: -10}, 270000}} {
		if got := facing(geom.Pt{}, c.to); got != c.want {
			t.Errorf("facing(%v) = %d, want %d", c.to, got, c.want)
		}
	}
}
