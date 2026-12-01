package combattest

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// ground is the arena with the optional Terrain: integer geometry only,
// the same predicates a map's edge table answers.
type ground struct {
	arena
	walls, noStand [][]geom.Pt
}

func groundOf(t *Terrain) ground {
	var g ground
	if t == nil {
		return g
	}
	g.walls, g.noStand = polys(t.Walls), polys(t.NoStand)
	return g
}

func polys(in [][]api.Vec2) [][]geom.Pt {
	out := make([][]geom.Pt, 0, len(in))
	for _, p := range in {
		q := make([]geom.Pt, len(p))
		for i, v := range p {
			q[i] = pt(v)
		}
		out = append(out, geom.CCW(q))
	}
	return out
}

// Standable: not inside or on a wall or an unstandable area.
func (g ground) Standable(p geom.Pt) bool {
	for _, set := range [][][]geom.Pt{g.walls, g.noStand} {
		for _, poly := range set {
			if geom.InsideOrOn(poly, p) {
				return false
			}
		}
	}
	return true
}

// SegmentBlocked: the segment touches a wall's boundary or lies inside it.
func (g ground) SegmentBlocked(a, b geom.Pt) bool {
	for _, poly := range g.walls {
		if geom.InsideOrOn(poly, a) || geom.InsideOrOn(poly, b) {
			return true
		}
		for i := range poly {
			if geom.SegmentsTouch(a, b, poly[i], poly[(i+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}
