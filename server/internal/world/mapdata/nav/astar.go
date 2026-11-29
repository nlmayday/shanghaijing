package nav

import "github.com/nlmayday/shanghaijing/server/internal/world/mapdata"

// node is an open-list entry; ties break on the smaller heuristic, then the
// smaller cell index, so a search is deterministic.
type node struct {
	f, h int32
	i    int32
}

func (a node) less(b node) bool {
	if a.f != b.f {
		return a.f < b.f
	}
	if a.h != b.h {
		return a.h < b.h
	}
	return a.i < b.i
}

// openHeap is a binary min-heap without container/heap's interface boxing.
type openHeap []node

func (h *openHeap) push(n node) {
	*h = append(*h, n)
	s := *h
	for k := len(s) - 1; k > 0; {
		p := (k - 1) / 2
		if !s[k].less(s[p]) {
			break
		}
		s[k], s[p] = s[p], s[k]
		k = p
	}
}

func (h *openHeap) pop() node {
	s := *h
	top := s[0]
	last := len(s) - 1
	s[0] = s[last]
	s = s[:last]
	for k := 0; ; {
		l, small := 2*k+1, k
		if l < len(s) && s[l].less(s[small]) {
			small = l
		}
		if l+1 < len(s) && s[l+1].less(s[small]) {
			small = l + 1
		}
		if small == k {
			break
		}
		s[k], s[small] = s[small], s[k]
		k = small
	}
	*h = s
	return top
}

// heuristic is the octile distance to the goal's cell less one diagonal
// step (the goal may be entered from a neighbour cell), never above the
// true remaining cost.
func (f *Finder) heuristic(i, goal int32) int32 {
	cols := int32(f.mesh.g.Cols())
	dx, dy := abs(i%cols-goal%cols), abs(i/cols-goal/cols)
	lo, hi := min(dx, dy), max(dx, dy)
	h := lo*f.mesh.diagMM + (hi-lo)*f.mesh.orthMM - f.mesh.diagMM
	return max(h, 0)
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// search runs A* from a's entry cells to any stamped goal cell and leaves
// the cell path, goal first, in f.cells.
func (f *Finder) search(a mapdata.Point, goalCell int32) bool {
	f.entryCells(a, func(i int32) {
		f.seen[i], f.cost[i], f.parent[i] = f.gen, 0, -1
		h := f.heuristic(i, goalCell)
		f.open.push(node{f: h, h: h, i: i})
	})
	cols := int32(f.mesh.g.Cols())
	for len(f.open) > 0 {
		cur := f.open.pop()
		if f.closed[cur.i] == f.gen {
			continue
		}
		f.closed[cur.i] = f.gen
		if f.goal[cur.i] == f.gen {
			f.trace(cur.i)
			return true
		}
		links := f.mesh.links[cur.i]
		for d := 0; d < 8; d++ {
			if links&(1<<d) == 0 {
				continue
			}
			nb := cur.i + int32(dirs[d][1])*cols + int32(dirs[d][0])
			step := f.mesh.orthMM
			if d%2 == 1 {
				step = f.mesh.diagMM
			}
			nc := f.cost[cur.i] + step
			if f.closed[nb] == f.gen || (f.seen[nb] == f.gen && f.cost[nb] <= nc) {
				continue
			}
			f.seen[nb], f.cost[nb], f.parent[nb] = f.gen, nc, cur.i
			h := f.heuristic(nb, goalCell)
			f.open.push(node{f: nc + h, h: h, i: nb})
		}
	}
	return false
}

func (f *Finder) trace(i int32) {
	f.cells = f.cells[:0]
	for ; i >= 0; i = f.parent[i] {
		f.cells = append(f.cells, i)
	}
}

// smooth turns the cell path into a polyline a, centres…, b and drops each
// corner the edge table lets the line skip: from the last kept point it
// advances while the line to the next point stays clear. Every consecutive
// raw step is already legal, so the result is too.
func (f *Finder) smooth(a, b mapdata.Point, dst []mapdata.Point) []mapdata.Point {
	g, cols := f.mesh.g, f.mesh.g.Cols()
	f.raw = append(f.raw[:0], a)
	for k := len(f.cells) - 1; k >= 0; k-- {
		i := int(f.cells[k])
		f.raw = append(f.raw, g.Centre(i%cols, i/cols))
	}
	f.raw = append(f.raw, b)
	m := f.mesh.m
	dst = append(dst, a)
	anchor := a
	for k := 1; k < len(f.raw)-1; k++ {
		if m.SegmentBlocked(anchor, f.raw[k+1]) {
			anchor = f.raw[k]
			dst = append(dst, anchor)
		}
	}
	return append(dst, b)
}
