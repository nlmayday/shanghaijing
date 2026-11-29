package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// moveSegments are movement-sized steps (0.3–3 m) on w01, half of them
// beside or across blocker edges, the rest on open ground.
var moveSegments = [][2]mapdata.Point{
	{{X: 21000, Y: 80000}, {X: 19500, Y: 80500}},     // into blk_qh_1's east edge
	{{X: 21000, Y: 70000}, {X: 21000, Y: 73000}},     // along blk_qh_1, clear
	{{X: 5000, Y: 59000}, {X: 7000, Y: 61000}},       // round the corner (6, 60)
	{{X: 100000, Y: 100000}, {X: 101500, Y: 101500}}, // open ground
	{{X: 205000, Y: 140000}, {X: 207000, Y: 140300}}, // into blk_qh_5
	{{X: 170000, Y: 20000}, {X: 172000, Y: 21000}},   // near blk_qh_4, clear
	{{X: 28000, Y: 28000}, {X: 28300, Y: 28000}},     // camp
	{{X: 60000, Y: 195000}, {X: 60000, Y: 197500}},   // into blk_qh_2's south edge
}

func TestSegmentBlockedDoesNotAllocate(t *testing.T) {
	m := w01(t)
	allocs := testing.AllocsPerRun(100, func() {
		for _, s := range moveSegments {
			m.SegmentBlocked(s[0], s[1])
		}
	})
	if allocs != 0 {
		t.Errorf("SegmentBlocked allocates %v times per pass", allocs)
	}
}

func BenchmarkSegmentBlocked(b *testing.B) {
	m := w01(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := moveSegments[i%len(moveSegments)]
		m.SegmentBlocked(s[0], s[1])
	}
}

func BenchmarkStandable(b *testing.B) {
	m := w01(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Standable(moveSegments[i%len(moveSegments)][1])
	}
}
