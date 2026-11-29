package geom_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// The sample map's probes are the judgement contract the baker, the world
// runtime and the client agree on (data/maps/README.md §5.1); the geometry
// package answers each one on the sample's blocker edge table.
const sampleDir = "../../../../data/maps/test_s05_square"

type sampleMap struct {
	size  geom.Pt
	polys [][]geom.Pt // counter-clockwise, from the edge table
}

func readJSON(t testing.TB, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(sampleDir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func loadSample(t testing.TB) sampleMap {
	var bake struct {
		Size struct {
			X int64 `json:"x_mm"`
			Y int64 `json:"y_mm"`
		} `json:"size_mm"`
		Blockers []struct {
			Edges [][4]int64 `json:"edges_mm"`
		} `json:"blockers"`
	}
	readJSON(t, "expected.bake.json", &bake)
	m := sampleMap{size: geom.Pt{X: bake.Size.X, Y: bake.Size.Y}}
	for _, b := range bake.Blockers {
		var poly []geom.Pt
		for _, e := range b.Edges {
			poly = append(poly, geom.Pt{X: e[0], Y: e[1]})
		}
		m.polys = append(m.polys, poly)
	}
	return m
}

func (m sampleMap) standable(p geom.Pt) bool {
	if p.X < 0 || p.Y < 0 || p.X > m.size.X || p.Y > m.size.Y {
		return false
	}
	for _, poly := range m.polys {
		if geom.InsideOrOn(poly, p) {
			return false
		}
	}
	return true
}

func (m sampleMap) blocked(a, b geom.Pt) bool {
	if !m.standable(a) || !m.standable(b) {
		return true
	}
	for _, poly := range m.polys {
		for i, c := range poly {
			if geom.SegmentsTouch(a, b, c, poly[(i+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}

func TestSampleProbes(t *testing.T) {
	m := loadSample(t)
	var p struct {
		Points []struct {
			Blocker   string `json:"blocker_id"`
			Edge      int    `json:"edge"`
			K         int    `json:"k"`
			Side      string `json:"side"`
			X         int64  `json:"x_mm"`
			Y         int64  `json:"y_mm"`
			Standable bool   `json:"standable"`
		} `json:"points"`
		Segments []struct {
			Name    string   `json:"name"`
			A       [2]int64 `json:"a_mm"`
			B       [2]int64 `json:"b_mm"`
			Blocked bool     `json:"blocked"`
		} `json:"segments"`
	}
	readJSON(t, "expected.probes.json", &p)
	if len(p.Points) != 254 || len(p.Segments) != 7 {
		t.Fatalf("probe file has %d points, %d segments; want 254, 7", len(p.Points), len(p.Segments))
	}
	for _, q := range p.Points {
		if got := m.standable(geom.Pt{X: q.X, Y: q.Y}); got != q.Standable {
			t.Errorf("probe %s edge %d k %d %s (%d, %d): standable %v, want %v",
				q.Blocker, q.Edge, q.K, q.Side, q.X, q.Y, got, q.Standable)
		}
	}
	for _, s := range p.Segments {
		a, b := geom.Pt{X: s.A[0], Y: s.A[1]}, geom.Pt{X: s.B[0], Y: s.B[1]}
		if got := m.blocked(a, b); got != s.Blocked {
			t.Errorf("segment %s: blocked %v, want %v", s.Name, got, s.Blocked)
		}
		if got := m.blocked(b, a); got != s.Blocked {
			t.Errorf("segment %s reversed: blocked %v, want %v", s.Name, got, s.Blocked)
		}
	}
}

func pt(x, y int64) geom.Pt { return geom.Pt{X: x, Y: y} }

var square = []geom.Pt{pt(8000, 4000), pt(12000, 4000), pt(12000, 10000), pt(8000, 10000)}

func TestInsideOrOnBoundaryCounts(t *testing.T) {
	cases := []struct {
		name string
		p    geom.Pt
		want bool
	}{
		{"inside", pt(10000, 7000), true},
		{"on west edge", pt(8000, 7000), true},
		{"on vertex", pt(8000, 4000), true},
		{"0.25 m west", pt(7750, 7000), false},
		{"1 mm west", pt(7999, 7000), false},
		{"level with a vertex, outside", pt(5000, 4000), false},
		{"north of the polygon", pt(10000, 10001), false},
	}
	for _, c := range cases {
		if got := geom.InsideOrOn(square, c.p); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// Orientation does not matter for the even-odd rule.
	cw := []geom.Pt{square[0], square[3], square[2], square[1]}
	if !geom.InsideOrOn(cw, pt(10000, 7000)) || geom.InsideOrOn(cw, pt(7999, 7000)) {
		t.Error("clockwise polygon answers differently")
	}
}

func TestSegmentsTouch(t *testing.T) {
	cases := []struct {
		name       string
		a, b, c, d geom.Pt
		want       bool
	}{
		{"crossing", pt(0, 0), pt(10, 10), pt(0, 10), pt(10, 0), true},
		{"T touch (end on the other)", pt(0, 5), pt(5, 5), pt(5, 0), pt(5, 10), true},
		{"touch at a shared end", pt(0, 0), pt(5, 5), pt(5, 5), pt(9, 0), true},
		{"collinear overlap", pt(0, 0), pt(10, 0), pt(5, 0), pt(15, 0), true},
		{"collinear, apart", pt(0, 0), pt(4, 0), pt(5, 0), pt(15, 0), false},
		{"parallel", pt(0, 0), pt(10, 0), pt(0, 1), pt(10, 1), false},
		{"misses by 1", pt(0, 0), pt(10, 0), pt(5, 1), pt(5, 10), false},
		{"zero length on the line", pt(5, 0), pt(5, 0), pt(0, 0), pt(10, 0), true},
		{"zero length off the line", pt(5, 1), pt(5, 1), pt(0, 0), pt(10, 0), false},
	}
	for _, c := range cases {
		if got := geom.SegmentsTouch(c.a, c.b, c.c, c.d); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if got := geom.SegmentsTouch(c.d, c.c, c.b, c.a); got != c.want {
			t.Errorf("%s swapped: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSmallPredicates(t *testing.T) {
	if geom.Cross(pt(0, 0), pt(4, 0), pt(0, 3)) != 12 || geom.Cross(pt(0, 0), pt(0, 3), pt(4, 0)) != -12 {
		t.Error("Cross sign or value")
	}
	if geom.Dot(pt(2, 3), pt(4, -5)) != -7 || geom.Dist2(pt(1, 1), pt(4, 5)) != 25 || geom.Sub(pt(5, 5), pt(2, 7)) != pt(3, -2) {
		t.Error("Dot, Dist2 or Sub")
	}
	if !geom.InBox(pt(5, 5), pt(10, 0), pt(0, 10)) || geom.InBox(pt(11, 5), pt(10, 0), pt(0, 10)) {
		t.Error("InBox")
	}
	if !geom.OnSegment(pt(5, 5), pt(0, 0), pt(10, 10)) || geom.OnSegment(pt(11, 11), pt(0, 0), pt(10, 10)) ||
		geom.OnSegment(pt(5, 6), pt(0, 0), pt(10, 10)) {
		t.Error("OnSegment")
	}
	if geom.Area2(square) != 2*4000*6000 || geom.Area2([]geom.Pt{square[0], square[3], square[2], square[1]}) >= 0 {
		t.Error("Area2")
	}
}

func TestCCWKeepsFirstVertex(t *testing.T) {
	cw := []geom.Pt{pt(14000, 12000), pt(14000, 16000), pt(18000, 12000)}
	got := geom.CCW(cw)
	want := []geom.Pt{pt(14000, 12000), pt(18000, 12000), pt(14000, 16000)}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("CCW(cw) = %v, want %v", got, want)
	}
	if cw[1] != pt(14000, 16000) {
		t.Error("CCW modified its input")
	}
	if g := geom.CCW(square); len(g) != 4 || g[1] != square[1] || g[3] != square[3] {
		t.Errorf("CCW of a ccw polygon changed it: %v", g)
	}
}

func TestInCircleBoundaryCounts(t *testing.T) {
	c := pt(17000, 4000)
	if !geom.InCircle(c, 2000, pt(19000, 4000)) || !geom.InCircle(c, 2000, c) || geom.InCircle(c, 2000, pt(17000, 6001)) {
		t.Error("InCircle: the rim is inside, 1 mm beyond is outside")
	}
}

func TestDistanceAtLeast(t *testing.T) {
	a, b := pt(0, 0), pt(10000, 0)
	if !geom.SegDistAtLeast(pt(5000, 3000), a, b, 3000) || geom.SegDistAtLeast(pt(5000, 3000), a, b, 3001) {
		t.Error("perpendicular distance exactly r")
	}
	if !geom.SegDistAtLeast(pt(-3000, 4000), a, b, 5000) || geom.SegDistAtLeast(pt(-3000, 4000), a, b, 5001) {
		t.Error("distance to the near end")
	}
	if !geom.SegDistAtLeast(pt(13000, 4000), a, b, 5000) || geom.SegDistAtLeast(pt(13000, 4000), a, b, 5001) {
		t.Error("distance to the far end")
	}
	if !geom.SegDistAtLeast(pt(3, 4), a, a, 5) || geom.SegDistAtLeast(pt(3, 4), a, a, 6) {
		t.Error("degenerate segment")
	}
	// Large coordinates go through the big-integer path.
	far := pt(220000, 220000)
	if !geom.SegDistAtLeast(pt(110000, 111000), a, far, 700) || geom.SegDistAtLeast(pt(110000, 111000), a, far, 708) {
		t.Error("long diagonal: distance is 1000/sqrt2 = 707.1 mm")
	}
	c, d := pt(0, 3000), pt(10000, 3000)
	if !geom.SegSegDistAtLeast(a, b, c, d, 3000) || geom.SegSegDistAtLeast(a, b, c, d, 3001) {
		t.Error("parallel segments exactly r apart")
	}
	if geom.SegSegDistAtLeast(a, b, pt(5000, -1), pt(5000, 1), 1) || !geom.SegSegDistAtLeast(a, b, pt(5000, -1), pt(5000, 1), 0) {
		t.Error("crossing segments: only r <= 0 passes")
	}
}

func TestPolyDistAtLeast(t *testing.T) {
	if geom.PolyDistAtLeast(square, pt(10000, 7000), 0) || geom.PolyDistAtLeast(square, pt(8000, 7000), 0) {
		t.Error("inside or on the boundary is never far enough")
	}
	if !geom.PolyDistAtLeast(square, pt(7000, 7000), 1000) || geom.PolyDistAtLeast(square, pt(7000, 7000), 1001) {
		t.Error("1 m west of the wall")
	}
}

func BenchmarkSegmentsTouch(b *testing.B) {
	p, q := pt(21000, 80000), pt(19500, 80500)
	c, d := pt(20000, 70000), pt(20000, 90000)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		geom.SegmentsTouch(p, q, c, d)
	}
}
