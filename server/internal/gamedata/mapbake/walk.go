package mapbake

import (
	"container/heap"
	"math"
)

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
	h := &walkHeap{}
	for _, i := range gr.entryCells(g, p) {
		d[i] = 0
		heap.Push(h, walkNode{i, 0})
	}
	for h.Len() > 0 {
		cur := heap.Pop(h).(walkNode)
		if cur.d > d[cur.i] {
			continue
		}
		c, r := cur.i%gr.cols, cur.i/gr.cols
		for _, nb := range gr.neighbours(cur.i) {
			step := int64(cellMM)
			if nb%gr.cols != c && nb/gr.cols != r {
				step = diagStepMM
			}
			if nd := cur.d + step; nd < d[nb] {
				d[nb] = nd
				heap.Push(h, walkNode{nb, nd})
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

type walkHeap []walkNode

func (h walkHeap) Len() int           { return len(h) }
func (h walkHeap) Less(a, b int) bool { return h[a].d < h[b].d }
func (h walkHeap) Swap(a, b int)      { h[a], h[b] = h[b], h[a] }
func (h *walkHeap) Push(x any)        { *h = append(*h, x.(walkNode)) }
func (h *walkHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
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
	measure := func(check string, from walkTarget, to []walkTarget, limitMS int64) {
		id, dist := gr.nearest(g, gr.walkFrom(g, from.p), to)
		switch {
		case dist == unreachable:
			c.add(check, from.id, "no walkable path to any of %d target(s)", len(to))
		case !withinWalk(dist, limitMS, r.WalkSpeedMMPerS):
			c.add(check, from.id, "nearest %s is a %d mm walk, over %d ms at %d mm/s", id, dist, limitMS, r.WalkSpeedMMPerS)
		}
	}
	if len(pools) > 0 {
		for _, s := range c.m.SpawnPoints {
			if g.standable(s.Circle.C) {
				measure(CheckCampWalk, walkTarget{s.ID, s.Circle.C}, pools, r.CampToPoolWalkMS)
			}
		}
	}
	if len(extracts) > 0 {
		for _, p := range pools {
			measure(CheckExtractWalk, p, extracts, r.PoolToExtractWalkMS)
		}
	}
}
