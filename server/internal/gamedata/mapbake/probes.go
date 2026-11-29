package mapbake

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// SegmentSpec is a hand-picked probe segment (data/maps/README.md §5.1).
// The map source format has no place for them, so a map that wants them
// keeps them in its expected probes file; shj-mapbake reads the names and
// end points from there and recomputes blocked.
type SegmentSpec struct {
	Name string
	A, B Pt
}

// Probes is the canonical map.probes.json of README §5.1, one trailing
// newline.
func Probes(m *Map, segs []SegmentSpec) []byte {
	g := newGeom(m)
	points := []any{}
	for i, poly := range g.blockers {
		points = append(points, edgeProbes(g, g.ids[i], poly)...)
	}
	segments := make([]any, 0, len(segs))
	for _, s := range segs {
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

// SegmentsFromProbes reads the segment names and end points of a probes
// file (its blocked values are ignored).
func SegmentsFromProbes(raw []byte) ([]SegmentSpec, error) {
	doc, err := yamlx.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("probes file: %w", err)
	}
	root, _ := doc.(map[string]any)
	list, ok := root["segments"].([]any)
	if !ok {
		return nil, fmt.Errorf("probes file: no segments list")
	}
	out := make([]SegmentSpec, 0, len(list))
	for i, it := range list {
		o, _ := it.(map[string]any)
		name, _ := o["name"].(string)
		a, okA := intPair(o["a_mm"])
		b, okB := intPair(o["b_mm"])
		if name == "" || !okA || !okB {
			return nil, fmt.Errorf("probes file: segment %d needs name, a_mm and b_mm", i)
		}
		out = append(out, SegmentSpec{Name: name, A: a, B: b})
	}
	return out, nil
}

func intPair(v any) (Pt, bool) {
	xy, ok := v.([]any)
	if !ok || len(xy) != 2 {
		return Pt{}, false
	}
	x, okx := xy[0].(int64)
	y, oky := xy[1].(int64)
	return Pt{x, y}, okx && oky
}
