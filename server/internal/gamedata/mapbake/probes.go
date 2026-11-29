package mapbake

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// SegmentSpec is a hand-picked probe segment (data/maps/README.md §5.1),
// read from the map source's probe_segments (DEC-2026-111①); its blocked
// value is always computed, never written by hand.
type SegmentSpec struct {
	Name string
	A, B Pt
}

// Probes is the canonical map.probes.json of README §5.1, one trailing
// newline.
func Probes(m *Map) []byte {
	g := newGeom(m)
	points := []any{}
	for i, poly := range g.blockers {
		points = append(points, edgeProbes(g, g.ids[i], poly)...)
	}
	segments := make([]any, 0, len(m.ProbeSegments))
	for _, s := range m.ProbeSegments {
		segments = append(segments, map[string]any{"name": s.Name, "a_mm": ptTree(s.A), "b_mm": ptTree(s.B),
			"blocked": g.blocked(s.A, s.B)})
	}
	tree := map[string]any{"map_id": m.ID, "source_hash": m.SourceHash, "probe_mm": int64(probeMM),
		"points": points, "segments": segments}
	return append(gamedata.CanonicalJSON(tree), '\n')
}

// edgeProbes places the in/out pairs along every edge of one blocker, in
// double precision exactly as README §5.1 states.
func edgeProbes(g *geom, id string, poly []Pt) []any {
	var out []any
	for e, a := range poly {
		b := poly[(e+1)%len(poly)]
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		l := math.Sqrt(dx*dx + dy*dy)
		nx, ny := dy/l, -dx/l
		for k := 1; float64(probeMM*k) <= l-probeMM; k++ {
			t := float64(probeMM*k) / l
			bx, by := float64(a.X)+dx*t, float64(a.Y)+dy*t
			for _, side := range []struct {
				name string
				sgn  float64
			}{{"out", 1}, {"in", -1}} {
				p := Pt{int64(math.Round(bx + side.sgn*probeMM*nx)), int64(math.Round(by + side.sgn*probeMM*ny))}
				out = append(out, map[string]any{"blocker_id": id, "edge": int64(e), "k": int64(k), "side": side.name,
					"x_mm": p.X, "y_mm": p.Y, "standable": g.standable(p)})
			}
		}
	}
	return out
}
