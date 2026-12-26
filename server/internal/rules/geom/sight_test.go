package geom_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// sightBox is the closed square [10, 20] m × [10, 20] m as four walls (mm).
var sightBox = []geom.Seg{
	{A: geom.Pt{X: 10000, Y: 10000}, B: geom.Pt{X: 20000, Y: 10000}},
	{A: geom.Pt{X: 20000, Y: 10000}, B: geom.Pt{X: 20000, Y: 20000}},
	{A: geom.Pt{X: 20000, Y: 20000}, B: geom.Pt{X: 10000, Y: 20000}},
	{A: geom.Pt{X: 10000, Y: 20000}, B: geom.Pt{X: 10000, Y: 10000}},
}

func TestSightBlocked(t *testing.T) {
	cases := []struct {
		name string
		a, b geom.Pt
		want bool
	}{
		{"clear beside the sightBox", geom.Pt{X: 0, Y: 5000}, geom.Pt{X: 30000, Y: 5000}, false},
		{"straight through the sightBox", geom.Pt{X: 0, Y: 15000}, geom.Pt{X: 30000, Y: 15000}, true},
		{"diagonal through the sightBox", geom.Pt{X: 5000, Y: 5000}, geom.Pt{X: 25000, Y: 25000}, true},
		{"one millimetre short of the edge", geom.Pt{X: 0, Y: 15000}, geom.Pt{X: 9999, Y: 15000}, false},
		{"ends on the edge", geom.Pt{X: 0, Y: 15000}, geom.Pt{X: 10000, Y: 15000}, true},
		{"runs along an edge", geom.Pt{X: 0, Y: 10000}, geom.Pt{X: 30000, Y: 10000}, true},
		{"grazes a corner", geom.Pt{X: 0, Y: 0}, geom.Pt{X: 20000, Y: 20000}, true},
		{"passes through a corner only", geom.Pt{X: 0, Y: 20000}, geom.Pt{X: 20000, Y: 0}, true},
		{"one millimetre past the corner", geom.Pt{X: 0, Y: 19999}, geom.Pt{X: 19999, Y: 0}, false},
		{"zero length outside", geom.Pt{X: 5000, Y: 5000}, geom.Pt{X: 5000, Y: 5000}, false},
	}
	for _, c := range cases {
		if got := geom.SightBlocked(c.a, c.b, sightBox); got != c.want {
			t.Errorf("%s: SightBlocked(%v, %v) = %v, want %v", c.name, c.a, c.b, got, c.want)
		}
		if got := geom.SightBlocked(c.b, c.a, sightBox); got != c.want {
			t.Errorf("%s reversed: SightBlocked(%v, %v) = %v, want %v (sight is symmetric)", c.name, c.b, c.a, got, c.want)
		}
	}
}

func TestSightBlockedNoWalls(t *testing.T) {
	if geom.SightBlocked(geom.Pt{}, geom.Pt{X: 220000, Y: 220000}, nil) {
		t.Error("no walls blocks nothing")
	}
}

// TestSightCutIsTheWallTest pins the per-wall predicate the map index calls
// to the same answer as the list form.
func TestSightCutIsTheWallTest(t *testing.T) {
	a, b := geom.Pt{X: 0, Y: 15000}, geom.Pt{X: 30000, Y: 15000}
	if !geom.SightCut(a, b, sightBox[1].A, sightBox[1].B) || geom.SightCut(a, b, sightBox[0].A, sightBox[0].B) {
		t.Error("SightCut: the east wall cuts y=15 m, the south wall does not")
	}
}

func TestSightBlockedDeterministic(t *testing.T) {
	a, b := geom.Pt{X: 1234, Y: 17777}, geom.Pt{X: 28888, Y: 12001}
	first := geom.SightBlocked(a, b, sightBox)
	for i := 0; i < 100; i++ {
		if geom.SightBlocked(a, b, sightBox) != first {
			t.Fatal("same input, different answer")
		}
	}
}

func TestSightBlockedDoesNotAllocate(t *testing.T) {
	a, b := geom.Pt{X: 0, Y: 15000}, geom.Pt{X: 30000, Y: 15000}
	if n := testing.AllocsPerRun(100, func() { geom.SightBlocked(a, b, sightBox) }); n != 0 {
		t.Errorf("SightBlocked allocates %v times", n)
	}
}

func BenchmarkSightBlocked(b *testing.B) {
	walls := make([]geom.Seg, 0, 64)
	for i := int64(0); i < 16; i++ {
		o := i * 12000
		walls = append(walls,
			geom.Seg{A: geom.Pt{X: o, Y: 50000}, B: geom.Pt{X: o + 5000, Y: 50000}},
			geom.Seg{A: geom.Pt{X: o + 5000, Y: 50000}, B: geom.Pt{X: o + 5000, Y: 55000}},
			geom.Seg{A: geom.Pt{X: o + 5000, Y: 55000}, B: geom.Pt{X: o, Y: 55000}},
			geom.Seg{A: geom.Pt{X: o, Y: 55000}, B: geom.Pt{X: o, Y: 50000}})
	}
	a, z := geom.Pt{X: 1000, Y: 1000}, geom.Pt{X: 190000, Y: 40000} // clear: every wall tested
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		geom.SightBlocked(a, z, walls)
	}
}
