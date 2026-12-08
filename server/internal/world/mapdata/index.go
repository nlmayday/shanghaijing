package mapdata

import "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// Spatial index of the blocker edge table: a uniform bucket grid, each
// bucket listing the blockers whose bounding box and the edges whose
// bounding box touch it (closed boxes). A point or segment only looks at
// the buckets its own bounding box covers; any shared point lies in one of
// them, so the index never changes an answer, only how many edges are
// tested.

// bucketMM is the bucket side. It is an engineering constant of the index,
// not a gameplay value: it trades memory against edges per query.
const bucketMM = 4000

type blocker struct {
	id      string
	min     Point
	max     Point
	polygon []Point // counter-clockwise
}

type edge struct {
	a, b     Point
	min, max Point
}

// index is compressed rows: bucket i's entries are items[start[i]:start[i+1]].
type index struct {
	cols, rows int
	edgeStart  []int32
	edgeItems  []int32
	blockStart []int32
	blockItems []int32
}

func newIndex(size Point, blockers []blocker, edges []edge) index {
	ix := index{cols: int(size.X/bucketMM) + 1, rows: int(size.Y/bucketMM) + 1}
	ix.edgeStart, ix.edgeItems = ix.fill(len(edges), func(i int) (Point, Point) { return edges[i].min, edges[i].max })
	ix.blockStart, ix.blockItems = ix.fill(len(blockers), func(i int) (Point, Point) { return blockers[i].min, blockers[i].max })
	return ix
}

func (ix *index) fill(n int, box func(int) (Point, Point)) ([]int32, []int32) {
	lists := make([][]int32, ix.cols*ix.rows)
	for i := 0; i < n; i++ {
		lo, hi := box(i)
		c0, r0, c1, r1 := ix.span(lo, hi)
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				lists[r*ix.cols+c] = append(lists[r*ix.cols+c], int32(i))
			}
		}
	}
	start := make([]int32, len(lists)+1)
	var items []int32
	for i, l := range lists {
		start[i] = int32(len(items))
		items = append(items, l...)
	}
	start[len(lists)] = int32(len(items))
	return start, items
}

func (ix *index) bucket(v int64, n int) int {
	return min(max(int(v/bucketMM), 0), n-1)
}

// span is the bucket range covering the closed box [lo, hi].
func (ix *index) span(lo, hi Point) (c0, r0, c1, r1 int) {
	return ix.bucket(lo.X, ix.cols), ix.bucket(lo.Y, ix.rows), ix.bucket(hi.X, ix.cols), ix.bucket(hi.Y, ix.rows)
}

func (m *Map) inMap(p Point) bool { return p.X >= 0 && p.Y >= 0 && p.X <= m.size.X && p.Y <= m.size.Y }

// Standable reports whether p is inside the map and not inside or on any
// blocker (README §4.5).
func (m *Map) Standable(p Point) bool {
	if !m.inMap(p) {
		return false
	}
	ix := &m.index
	b := ix.bucket(p.Y, ix.rows)*ix.cols + ix.bucket(p.X, ix.cols)
	for _, bi := range ix.blockItems[ix.blockStart[b]:ix.blockStart[b+1]] {
		blk := &m.blockers[bi]
		if geom.InBox(p, blk.min, blk.max) && geom.InsideOrOn(blk.polygon, p) {
			return false
		}
	}
	return true
}

// WallsNear appends to buf, once each, the blocker edges whose bounding
// boxes meet the closed box lo–hi (move.Walls, for the wall slide).
func (m *Map) WallsNear(lo, hi Point, buf []geom.Seg) []geom.Seg {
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
				buf = appendOnce(buf, geom.Seg{A: e.a, B: e.b})
			}
		}
	}
	return buf
}

func appendOnce(buf []geom.Seg, s geom.Seg) []geom.Seg {
	for _, x := range buf {
		if x == s {
			return buf
		}
	}
	return append(buf, s)
}

// SegmentBlocked reports whether the straight step a→b is blocked: an end
// is not standable, or the segment touches any blocker edge (crossing,
// grazing a vertex, running along an edge or ending on it all block;
// README §4.5).
func (m *Map) SegmentBlocked(a, b Point) bool {
	if !m.Standable(a) || !m.Standable(b) {
		return true
	}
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
				if geom.SegmentsTouch(a, b, e.a, e.b) {
					return true
				}
			}
		}
	}
	return false
}
