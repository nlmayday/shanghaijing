package mapdata

import "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// SightBlocked reports whether a blocker edge cuts the sight line a→b
// (geom.SightCut: any shared point hides, units never do). Unlike
// SegmentBlocked it does not ask whether the ends are standable: a ground
// point inside a blocker is hidden by the edge the line enters through,
// and a point beyond the map's edge is not hidden (the outline is not a
// wall). Read-only, no allocation.
func (m *Map) SightBlocked(a, b Point) bool { return m.edgeTouched(a, b) }

// edgeTouched reports whether segment ab shares a point with any blocker
// edge, looking only at the edges the index lists for its bounding box.
func (m *Map) edgeTouched(a, b Point) bool {
	lo, hi := pt(min(a.X, b.X), min(a.Y, b.Y)), pt(max(a.X, b.X), max(a.Y, b.Y))
	ix := &m.index
	c0, r0, c1, r1 := ix.span(lo, hi)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			bk := r*ix.cols + c
			for _, ei := range ix.edgeItems[ix.edgeStart[bk]:ix.edgeStart[bk+1]] {
				e := &m.edges[ei]
				if e.max.X < lo.X || e.min.X > hi.X || e.max.Y < lo.Y || e.min.Y > hi.Y {
					continue
				}
				if geom.SightCut(a, b, e.a, e.b) {
					return true
				}
			}
		}
	}
	return false
}
