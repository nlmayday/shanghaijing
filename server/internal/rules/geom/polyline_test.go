package geom_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// NearPolyline answers "within r of the route" (03_content/10 §5.1 稀有巡游
// 路线外 25 m) the same way SegDistAtLeast does, without allocating.
func TestNearPolyline(t *testing.T) {
	route := []geom.Pt{{0, 0}, {100_000, 0}, {100_000, 100_000}}
	for _, c := range []struct {
		p    geom.Pt
		want bool
	}{
		{geom.Pt{50_000, 25_000}, true},       // on the boundary of the first leg
		{geom.Pt{50_000, 25_001}, false},      // just outside
		{geom.Pt{75_000, 50_000}, true},       // 25 m left of the second leg
		{geom.Pt{-17_000, -17_000}, true},     // round the first vertex (24.04 m)
		{geom.Pt{-18_000, -18_000}, false},    // 25.46 m
		{geom.Pt{210_000, 210_000}, false},    // far beyond the end
		{geom.Pt{100_000, 125_000}, true},     // the end vertex
		{geom.Pt{219_000, -219_000}, false},   // large coordinates
		{geom.Pt{100_000 + 24_999, 50}, true}, // corner
	} {
		if got := geom.NearPolyline(c.p, route, 25_000); got != c.want {
			t.Errorf("NearPolyline(%v) = %v, want %v", c.p, got, c.want)
		}
		far := true
		for i := 1; i < len(route); i++ {
			far = far && geom.SegDistAtLeast(c.p, route[i-1], route[i], 25_001)
		}
		if far == c.want {
			t.Errorf("%v disagrees with SegDistAtLeast", c.p)
		}
	}
	if !geom.NearPolyline(geom.Pt{1, 1}, []geom.Pt{{0, 0}}, 2) || geom.NearPolyline(geom.Pt{5, 5}, nil, 2) {
		t.Error("single point or empty route")
	}
	if n := testing.AllocsPerRun(100, func() { geom.NearPolyline(geom.Pt{75_000, 50_000}, route, 25_000) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
