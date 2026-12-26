package mapbake

import "math"

// Walking-time limits of 02_requirements/09§3.1 as bake rules: the walk is
// measured on the navigation grid (eight neighbours, no corner cutting, the
// same moves as reach.go), cell centre to cell centre, an orthogonal step
// costing cellMM and a diagonal one diagStepMM. A walk of d mm passes a limit
// of t ms at speed v mm/s when d·1000 ≤ t·v (integer comparison). Disabled
// objects are skipped (DEC-2026-111④).

// diagStepMM is cellMM·√2 truncated to whole millimetres.
const diagStepMM = cellMM * 1414 / 1000

const unreachable = math.MaxInt64

// walkFrom returns the walking distance in mm from p to every cell,
// unreachable where there is no path.
func (gr *grid) walkFrom(g *geom, p Pt) []int64 {
	d := make([]int64, len(gr.walk))
	for i := range d {
		d[i] = unreachable
	}
	var h walkHeap
	for _, i := range gr.entryCells(g, p) {
		d[i] = 0
		h.push(walkNode{i, 0})
	}
	nbs := make([]int, 0, 8)
	for len(h) > 0 {
		cur := h.pop()
		if cur.d > d[cur.i] {
			continue
		}
		c, r := cur.i%gr.cols, cur.i/gr.cols
		nbs = gr.neighbours(nbs[:0], cur.i)
		for _, nb := range nbs {
			step := int64(cellMM)
			if nb%gr.cols != c && nb/gr.cols != r {
				step = diagStepMM
			}
			if nd := cur.d + step; nd < d[nb] {
				d[nb] = nd
				h.push(walkNode{nb, nd})
			}
		}
	}
	return d
}

// walkTo is the distance from walkFrom's field d to the point p.
func (gr *grid) walkTo(g *geom, d []int64, p Pt) int64 {
	best := int64(unreachable)
	for _, i := range gr.entryCells(g, p) {
		best = min(best, d[i])
	}
	return best
}

type walkNode struct {
	i int
	d int64
}

// walkHeap is a binary min-heap on d, the container/heap algorithm written
// for walkNode so a push or pop does not box the node into an interface
// (one allocation per step of a search over ~200 000 cells).
type walkHeap []walkNode

func (h *walkHeap) push(n walkNode) {
	*h = append(*h, n)
	q := *h
	for j := len(q) - 1; j > 0; {
		i := (j - 1) / 2
		if q[i].d <= q[j].d {
			break
		}
		q[i], q[j] = q[j], q[i]
		j = i
	}
}

func (h *walkHeap) pop() walkNode {
	q := *h
	n := len(q) - 1
	q[0], q[n] = q[n], q[0]
	for i := 0; ; {
		j := 2*i + 1
		if j >= n {
			break
		}
		if k := j + 1; k < n && q[k].d < q[j].d {
			j = k
		}
		if q[j].d >= q[i].d {
			break
		}
		q[i], q[j] = q[j], q[i]
		i = j
	}
	*h = q[:n]
	return q[n]
}

type walkTarget struct {
	id string
	p  Pt
}

// nearest finds the target with the shortest walk in field d.
func (gr *grid) nearest(g *geom, d []int64, targets []walkTarget) (string, int64) {
	id, best := "", int64(unreachable)
	for _, t := range targets {
		if v := gr.walkTo(g, d, t.p); v < best {
			id, best = t.id, v
		}
	}
	return id, best
}

func withinWalk(distMM, limitMS, speedMMPerS int64) bool {
	return distMM != unreachable && distMM*msPerSecond <= limitMS*speedMMPerS
}

// walkTimes: every spawn point reaches its nearest enabled spawn circle, and
// every enabled spawn circle its nearest enabled extraction point, within
// the limits. A map without enabled pools (or extraction points) has nothing
// to measure for that rule.
func (c *checker) walkTimes(g *geom, gr *grid, r Rules) {
	var pools, extracts []walkTarget
	for _, s := range c.m.SpawnCircles {
		if s.Enabled && g.standable(s.Circle.C) {
			pools = append(pools, walkTarget{s.ID, s.Circle.C})
		}
	}
	for _, mk := range c.m.Markers {
		if mk.Enabled && mk.Type == ExtractionMarker && g.standable(mk.Circle.C) {
			extracts = append(extracts, walkTarget{mk.ID, mk.Circle.C})
		}
	}
	report := func(check, from string, to int, id string, dist, limitMS int64) {
		switch {
		case dist == unreachable:
			c.add(check, from, "no walkable path to any of %d target(s)", to)
		case !withinWalk(dist, limitMS, r.WalkSpeedMMPerS):
			c.add(check, from, "nearest %s is a %d mm walk, over %d ms at %d mm/s", id, dist, limitMS, r.WalkSpeedMMPerS)
		}
	}
	if len(pools) > 0 {
		for _, s := range c.m.SpawnPoints {
			if g.standable(s.Circle.C) {
				id, dist := gr.nearest(g, gr.walkFrom(g, s.Circle.C), pools)
				report(CheckCampWalk, s.ID, len(pools), id, dist, r.CampToPoolWalkMS)
			}
		}
	}
	if len(extracts) > 0 && len(pools) > 0 {
		fields := gr.fieldsFrom(g, extracts)
		for _, p := range pools {
			id, dist := gr.nearestBack(g, fields, extracts, p.p)
			report(CheckExtractWalk, p.id, len(extracts), id, dist, r.PoolToExtractWalkMS)
		}
	}
}

// fieldsFrom is walkFrom of every target. Walking distance on the grid is
// symmetric (equal step costs both ways, and a diagonal step needs the same
// two orthogonal cells in either direction; entry cells seed the start and
// end the walk alike), so the walk from a pool to an extraction point equals
// the walk back. A map has a few extraction points and some 70 pools: one
// search per extraction point instead of one per pool.
func (gr *grid) fieldsFrom(g *geom, targets []walkTarget) [][]int64 {
	fields := make([][]int64, len(targets))
	for k, t := range targets {
		fields[k] = gr.walkFrom(g, t.p)
	}
	return fields
}

// nearestBack is nearest for the walk from p, read off the targets' own
// fields; ties go to the earlier target, as in nearest.
func (gr *grid) nearestBack(g *geom, fields [][]int64, targets []walkTarget, p Pt) (string, int64) {
	id, best := "", int64(unreachable)
	for k, t := range targets {
		if v := gr.walkTo(g, fields[k], p); v < best {
			id, best = t.id, v
		}
	}
	return id, best
}
