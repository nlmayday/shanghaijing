package mapbake

import (
	"fmt"
	"math"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Props are decorative pieces (data/maps/README.md "摆件 props"): art only,
// no gameplay meaning. A prop whose art the footprint table lists becomes a
// blocker (propblock.go, README §2.7); otherwise it never blocks, never
// reaches the grid or the probes and the checks do not read it. A source item is a single piece at
// (x_m, y_m) or a run along a polyline; Parse expands both into Map.Props.

// Prop is one expanded piece.
type Prop struct {
	ID     string // source id, or <id>#<n> for a run piece
	ArtID  string
	At     Pt
	Mirror bool // horizontal mirror of the image
	base   string
	n      int // 0 for a single piece, 1.. for run pieces
	// Run geometry, for footprints: spacing is 0 for a single piece; a
	// straight run piece has dirA = its segment end minus start; a corner
	// piece has dirA, dirB = the previous and next polyline points minus
	// the corner.
	spacing    int64
	corner     bool
	dirA, dirB Pt
}

// runPiece is a run piece before numbering: its arc position orders it.
type runPiece struct {
	arc        int64
	corner     bool
	at         Pt
	mirror     bool
	dirA, dirB Pt
}

// props reads and expands the props list; ids are unique by the source's
// object-ID rule (data-check), the order is fixed by sortProps.
func (p *parser) props(root map[string]any) []Prop {
	var out []Prop
	for _, o := range p.list(root, "props") {
		out = append(out, p.prop(o)...)
	}
	sortProps(out)
	return out
}

func (p *parser) prop(o map[string]any) []Prop {
	id := p.id(o)
	art, _ := o["art_id"].(string)
	if art == "" {
		p.fail(id, "art_id missing")
	}
	_, hasX := o["x_m"]
	_, hasY := o["y_m"]
	_, hasAlong := o["along"]
	switch {
	case hasAlong && (hasX || hasY):
		p.fail(id, "both x_m/y_m and along; write one")
	case hasAlong:
		return p.run(o, id, art)
	case !hasX || !hasY:
		p.fail(id, "neither x_m, y_m nor along")
	}
	if _, ok := o["corner_art_id"]; ok {
		p.fail(id, "corner_art_id only goes with along")
	}
	mirror, _ := o["mirror"].(bool)
	return []Prop{{ID: id, ArtID: art, At: pt(p.mm(o, "x_m", id), p.mm(o, "y_m", id)), Mirror: mirror, base: id}}
}

func (p *parser) run(o map[string]any, id, art string) []Prop {
	if _, ok := o["mirror"]; ok {
		p.fail(id, "mirror is automatic along a run")
	}
	pts := p.points(o["along"], id)
	spacing, ok := mapsrc.MM(o["spacing_m"])
	if !ok || spacing <= 0 {
		p.fail(id, "spacing_m missing or not positive")
		return nil
	}
	if len(pts) < 2 {
		p.fail(id, "along needs at least two points")
		return nil
	}
	corner, _ := o["corner_art_id"].(string)
	pieces := runPieces(pts, spacing, corner != "")
	if len(pieces) == 0 {
		p.fail(id, "run shorter than one spacing_m: no piece")
	}
	out := make([]Prop, len(pieces))
	for i, rp := range pieces {
		a := art
		if rp.corner {
			a = corner
		}
		out[i] = Prop{ID: fmt.Sprintf("%s#%d", id, i+1), ArtID: a, At: rp.at, Mirror: rp.mirror, base: id, n: i + 1,
			spacing: spacing, corner: rp.corner, dirA: rp.dirA, dirB: rp.dirB}
	}
	return out
}

// runPieces places floor(length / spacing) pieces at (k + ½)·spacing along
// the polyline (each piece fits on it) and, with corners, one corner piece
// at every interior vertex, all in arc order (a corner after a piece at the
// same arc). A piece on a segment that runs mostly north–south is mirrored.
func runPieces(pts []Pt, spacing int64, corners bool) []runPiece {
	lens := make([]int64, len(pts)-1)
	var total int64
	for i := range lens {
		lens[i] = segLen(pts[i], pts[i+1])
		total += lens[i]
	}
	var out []runPiece
	seg, start := 0, int64(0)
	for k := int64(0); (k+1)*spacing <= total; k++ {
		s := k*spacing + spacing/2
		for seg < len(lens)-1 && s > start+lens[seg] {
			start += lens[seg]
			seg++
		}
		a, b := pts[seg], pts[seg+1]
		out = append(out, runPiece{arc: s, at: lerp(a, b, s-start, lens[seg]), mirror: northSouth(a, b), dirA: rgeom.Sub(b, a)})
	}
	if corners {
		var arc int64
		for i := 1; i < len(pts)-1; i++ {
			arc += lens[i-1]
			out = append(out, runPiece{arc: arc, corner: true, at: pts[i],
				dirA: rgeom.Sub(pts[i-1], pts[i]), dirB: rgeom.Sub(pts[i+1], pts[i])})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].arc != out[j].arc {
			return out[i].arc < out[j].arc
		}
		return !out[i].corner && out[j].corner
	})
	return out
}

// segLen is the segment length in whole millimetres (rounded).
func segLen(a, b Pt) int64 {
	return int64(math.Round(math.Sqrt(float64(rgeom.Dist2(a, b)))))
}

// lerp is the point d of l millimetres from a towards b, rounded to the
// millimetre.
func lerp(a, b Pt, d, l int64) Pt {
	if l == 0 {
		return a
	}
	return pt(a.X+rgeom.RoundDiv((b.X-a.X)*d, l), a.Y+rgeom.RoundDiv((b.Y-a.Y)*d, l))
}

func northSouth(a, b Pt) bool {
	dx, dy := b.X-a.X, b.Y-a.Y
	return dy*dy > dx*dx
}

// sortProps orders by source id, then by piece number.
func sortProps(ps []Prop) {
	sort.SliceStable(ps, func(i, j int) bool {
		if ps[i].base != ps[j].base {
			return ps[i].base < ps[j].base
		}
		return ps[i].n < ps[j].n
	})
}

func propsTree(ps []Prop) []any {
	out := make([]any, len(ps))
	for i, p := range ps {
		out[i] = map[string]any{"id": p.ID, "art_id": p.ArtID, "x_mm": p.At.X, "y_mm": p.At.Y, "mirror": p.Mirror}
	}
	return out
}
