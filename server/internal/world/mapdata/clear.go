package mapdata

import "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// Clearance for placing a body (dev host 2026-12-17: a save 1.6 mm outside
// a blocker edge). A point is clear for radius r when it is standable and
// at least r from every blocker edge; NearestClear finds the nearest clear
// point around one that is not. Only joins and server placements use it,
// never the tick.

// Search lattice of NearestClear. Engineering constants of the search, not
// gameplay values: the step bounds how far past the radius a snapped body
// may stand, the reach how far a save may be carried before the caller
// gives up and uses a spawn point.
const (
	SnapStepMM  = 100
	SnapReachMM = 10_000
)

// Clear reports whether p is standable and at least r (mm) from every
// blocker edge.
func (m *Map) Clear(p Point, r int64) bool {
	if !m.Standable(p) {
		return false
	}
	lo, hi := pt(p.X-r, p.Y-r), pt(p.X+r, p.Y+r)
	ix := &m.index
	c0, r0, c1, r1 := ix.span(lo, hi)
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			bk := row*ix.cols + col
			for _, ei := range ix.edgeItems[ix.edgeStart[bk]:ix.edgeStart[bk+1]] {
				e := &m.edges[ei]
				if e.max.X < lo.X || e.min.X > hi.X || e.max.Y < lo.Y || e.min.Y > hi.Y {
					continue
				}
				if !geom.SegDistAtLeast(p, e.a, e.b, r) {
					return false
				}
			}
		}
	}
	return true
}

// Clearer is a map that can tell clear points (*Map).
type Clearer interface {
	Clear(p Point, r int64) bool
}

// NearestClear is the clear point for radius r nearest to p on the lattice
// of SnapStepMM around p, within SnapReachMM (Chebyshev); p itself when it
// is clear. Square rings are searched outward; a ring stops the search once
// its inner distance exceeds the best found, so the result is the nearest
// lattice point; among equally near ones the inner ring wins, then ring
// order (from the west end of the south side, counter-clockwise).
// Deterministic for the same map.
// ok is false when no lattice point within the reach is clear.
func NearestClear(m Clearer, p Point, r int64) (Point, bool) {
	if m.Clear(p, r) {
		return p, true
	}
	var best Point
	bestD2 := int64(-1)
	for k := int64(1); k*SnapStepMM <= SnapReachMM; k++ {
		if inner := k * SnapStepMM; bestD2 >= 0 && inner*inner > bestD2 {
			break
		}
		ringNearest(m, p, r, k, &best, &bestD2)
	}
	return best, bestD2 >= 0
}

// ringNearest updates best with the clear points of ring k around p.
func ringNearest(m Clearer, p Point, r, k int64, best *Point, bestD2 *int64) {
	try := func(i, j int64) {
		q := pt(p.X+i*SnapStepMM, p.Y+j*SnapStepMM)
		d2 := geom.Dist2(p, q)
		if (*bestD2 < 0 || d2 < *bestD2) && m.Clear(q, r) {
			*best, *bestD2 = q, d2
		}
	}
	for i := -k; i < k; i++ { // south, west to east
		try(i, -k)
	}
	for j := -k; j < k; j++ { // east, south to north
		try(k, j)
	}
	for i := k; i > -k; i-- { // north, east to west
		try(i, k)
	}
	for j := k; j > -k; j-- { // west, north to south
		try(-k, j)
	}
}
