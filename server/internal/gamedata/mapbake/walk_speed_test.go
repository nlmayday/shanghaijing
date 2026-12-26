package mapbake

import (
	"os"
	"path/filepath"
	"testing"
)

// walkTimes measures pool → extraction walks from the extraction points'
// fields (fieldsFrom, nearestBack); that rests on the grid walk being
// symmetric, entry cells included. The sample map has slanted blockers, so
// some of these points sit in blocked cells and enter through a neighbour.
func TestWalkIsSymmetric(t *testing.T) {
	m := mustParse(t, string(readFile(t, filepath.Join(sampleDir, "map.yaml"))))
	g := newGeom(m)
	gr := newGrid(m, g)
	var pts []Pt
	for _, s := range m.SpawnPoints {
		pts = append(pts, s.Circle.C)
	}
	for _, s := range m.RespawnPoints {
		pts = append(pts, s.Circle.C)
	}
	for _, s := range m.SpawnCircles {
		pts = append(pts, s.Circle.C)
	}
	for _, b := range m.Blockers {
		for _, v := range b.Polygon { // just outside each vertex: blocked or slanted cells
			pts = append(pts, pt(v.X+cellMM/3, v.Y-cellMM/3), pt(v.X-cellMM/3, v.Y+cellMM/3))
		}
	}
	var stand []Pt
	for _, p := range pts {
		if g.standable(p) {
			stand = append(stand, p)
		}
	}
	if len(stand) < 6 {
		t.Fatalf("only %d standable probe points", len(stand))
	}
	fields := make([][]int64, len(stand))
	for i, p := range stand {
		fields[i] = gr.walkFrom(g, p)
	}
	for i, a := range stand {
		for j, b := range stand {
			if ab, ba := gr.walkTo(g, fields[i], b), gr.walkTo(g, fields[j], a); ab != ba {
				t.Errorf("walk %v→%v is %d mm, back %d mm", a, b, ab, ba)
			}
		}
	}
	targets := []walkTarget{{"x", stand[1]}, {"y", stand[2]}, {"z", stand[3]}}
	wantID, want := gr.nearest(g, gr.walkFrom(g, stand[0]), targets)
	if id, got := gr.nearestBack(g, gr.fieldsFrom(g, targets), targets, stand[0]); id != wantID || got != want {
		t.Errorf("nearestBack %s %d, nearest %s %d", id, got, wantID, want)
	}
}

// BenchmarkBakeW03 bakes the 220 m w03 map with the formal rules: the
// walkability grid (every cell against every blocker) and the walking-time
// searches dominate.
func BenchmarkBakeW03(b *testing.B) {
	rules := formalRules(b)
	src, err := os.ReadFile(filepath.Join(mapsRoot, "w03", "map.yaml"))
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if _, err := Bake(src, rules); err != nil {
			b.Fatal(err)
		}
	}
}
