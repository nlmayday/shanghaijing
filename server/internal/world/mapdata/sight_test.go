package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// sightLines are skill-sized sight lines (up to 20 m) on w01.
var sightLines = []struct {
	name string
	a, b mapdata.Point
	want bool
}{
	{"across cliff blk_qh_1 east to west", mapdata.Point{X: 22000, Y: 80000}, mapdata.Point{X: 3000, Y: 80000}, true},
	{"along cliff blk_qh_1's east face", mapdata.Point{X: 22000, Y: 70000}, mapdata.Point{X: 22000, Y: 76000}, false},
	{"open ground", mapdata.Point{X: 100000, Y: 100000}, mapdata.Point{X: 105000, Y: 104000}, false},
	{"into the cliff (ground point inside a blocker)", mapdata.Point{X: 22000, Y: 80000}, mapdata.Point{X: 12000, Y: 80000}, true},
	{"round the cliff's south-west corner", mapdata.Point{X: 8500, Y: 58800}, mapdata.Point{X: 3000, Y: 58000}, false},
	{"cut by the cliff's south-west corner", mapdata.Point{X: 8500, Y: 58800}, mapdata.Point{X: 4200, Y: 63500}, true},
	{"into blk_qh_2 from the south", mapdata.Point{X: 60000, Y: 190000}, mapdata.Point{X: 60000, Y: 205000}, true},
}

func TestSightBlockedOnW01(t *testing.T) {
	m := w01(t)
	for _, s := range sightLines {
		if got := m.SightBlocked(s.a, s.b); got != s.want {
			t.Errorf("%s: SightBlocked(%v, %v) = %v, want %v", s.name, s.a, s.b, got, s.want)
		}
		if got := m.SightBlocked(s.b, s.a); got != s.want {
			t.Errorf("%s reversed: = %v, want %v", s.name, got, s.want)
		}
	}
}

// TestSightAgreesWithMovementBetweenStandablePoints: between two standable
// points sight and a straight step see the same walls (one edge table,
// README §4.5's boundary-blocks rule).
func TestSightAgreesWithMovementBetweenStandablePoints(t *testing.T) {
	m := w01(t)
	for _, s := range moveSegments {
		if !m.Standable(s[0]) || !m.Standable(s[1]) {
			continue
		}
		if m.SightBlocked(s[0], s[1]) != m.SegmentBlocked(s[0], s[1]) {
			t.Errorf("%v→%v: sight %v, movement %v", s[0], s[1], m.SightBlocked(s[0], s[1]), m.SegmentBlocked(s[0], s[1]))
		}
	}
}

func TestSightBlockedDoesNotAllocate(t *testing.T) {
	m := w01(t)
	allocs := testing.AllocsPerRun(100, func() {
		for _, s := range sightLines {
			m.SightBlocked(s.a, s.b)
		}
	})
	if allocs != 0 {
		t.Errorf("SightBlocked allocates %v times per pass", allocs)
	}
}

func BenchmarkSightBlocked(b *testing.B) {
	m := w01(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sightLines[i%len(sightLines)]
		m.SightBlocked(s.a, s.b)
	}
}
