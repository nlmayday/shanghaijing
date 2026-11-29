// Package nav finds paths on a map's 0.5 m navigation grid (data/maps/
// README.md §4.3) for monsters and for checking that a click-to-move target
// is reachable (P1-A02).
//
// Moves follow DEC-2026-111②: eight neighbours, a diagonal step only when
// both orthogonal neighbours are walkable (no corner cutting), an orthogonal
// step costing one cell and a diagonal one cell·1414/1000 (the baker's walk
// metric). On top of that every grid step, and the steps from the start and
// to the goal, passes the edge-table judgement Map.SegmentBlocked, so a
// returned polyline is legal segment by segment (05_technology/01§8.1).
package nav

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// ErrUnreachable means there is no legal path: an end is not standable or
// no grid path joins them.
var ErrUnreachable = errors.New("nav: target unreachable")

// The eight neighbour directions; dirs 0–3 are the forward half, 4–7 their
// opposites (d+4).
var dirs = [8][2]int{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}}

// Diagonal step factor, the baker's walk metric (data/maps/README.md §2.5).
const (
	diagNum = 1414
	diagDen = 1000
)

// Mesh is the immutable link table of one map: for every cell, a bit per
// direction saying the step to that neighbour is legal. Build it once per
// loaded map and share it.
type Mesh struct {
	m      *mapdata.Map
	g      *mapdata.Grid
	links  []uint8
	orthMM int32
	diagMM int32
}

// NewMesh builds the link table, checking each grid step on the edge table.
func NewMesh(m *mapdata.Map) *Mesh {
	g := m.Grid()
	cell := int32(g.CellMM())
	mesh := &Mesh{m: m, g: g, links: make([]uint8, g.Cols()*g.Rows()), orthMM: cell, diagMM: cell * diagNum / diagDen}
	for r := 0; r < g.Rows(); r++ {
		for c := 0; c < g.Cols(); c++ {
			for d := 0; d < 4; d++ {
				nc, nr := c+dirs[d][0], r+dirs[d][1]
				if mesh.stepLegal(c, r, nc, nr) {
					mesh.links[r*g.Cols()+c] |= 1 << d
					mesh.links[nr*g.Cols()+nc] |= 1 << (d + 4)
				}
			}
		}
	}
	return mesh
}

func (mesh *Mesh) stepLegal(c, r, nc, nr int) bool {
	g := mesh.g
	if !g.Walkable(c, r) || !g.Walkable(nc, nr) {
		return false
	}
	if nc != c && nr != r && (!g.Walkable(nc, r) || !g.Walkable(c, nr)) {
		return false
	}
	return !mesh.m.SegmentBlocked(g.Centre(c, r), g.Centre(nc, nr))
}

// Finder holds the scratch buffers of one path search. It is not safe for
// concurrent use: give each map loop its own. After the first searches it
// does not allocate.
type Finder struct {
	mesh   *Mesh
	gen    uint32
	seen   []uint32 // == gen: cost and parent valid this search
	closed []uint32 // == gen: expanded
	goal   []uint32 // == gen: a goal cell
	cost   []int32
	parent []int32
	open   openHeap
	cells  []int32
	raw    []mapdata.Point
}

// NewFinder makes a finder over a mesh.
func NewFinder(mesh *Mesh) *Finder {
	n := len(mesh.links)
	return &Finder{mesh: mesh, seen: make([]uint32, n), closed: make([]uint32, n), goal: make([]uint32, n),
		cost: make([]int32, n), parent: make([]int32, n)}
}

// Path appends to dst a polyline from a to b, a and b included, whose every
// segment passes Map.SegmentBlocked. A clear straight line is returned as
// is; otherwise the grid path is shortened by dropping corners the edge
// table lets it skip. No path is ErrUnreachable.
func (f *Finder) Path(a, b mapdata.Point, dst []mapdata.Point) ([]mapdata.Point, error) {
	m := f.mesh.m
	if !m.Standable(a) || !m.Standable(b) {
		return dst, fmt.Errorf("%w: end not standable (%v → %v)", ErrUnreachable, a, b)
	}
	if !m.SegmentBlocked(a, b) {
		return append(dst, a, b), nil
	}
	f.nextGen()
	goalCell, ok := f.markGoal(b)
	if !ok || !f.search(a, goalCell) {
		return dst, fmt.Errorf("%w: no path from %v to %v", ErrUnreachable, a, b)
	}
	return f.smooth(a, b, dst), nil
}

func (f *Finder) nextGen() {
	f.gen++
	if f.gen == 0 { // wrapped: clear stamps once every 2³² searches
		clear(f.seen)
		clear(f.closed)
		clear(f.goal)
		f.gen = 1
	}
	f.open = f.open[:0]
}

// entryCells calls fn for each walkable cell of p's 3×3 neighbourhood whose
// centre p reaches in an unblocked straight line (a point beside a slanted
// edge may sit in a blocked cell).
func (f *Finder) entryCells(p mapdata.Point, fn func(i int32)) {
	g := f.mesh.g
	c0, r0 := g.CellOf(p)
	for dr := -1; dr <= 1; dr++ {
		for dc := -1; dc <= 1; dc++ {
			c, r := c0+dc, r0+dr
			if g.Walkable(c, r) && !f.mesh.m.SegmentBlocked(p, g.Centre(c, r)) {
				fn(int32(r*g.Cols() + c))
			}
		}
	}
}

// markGoal stamps the goal's entry cells and returns the goal's own cell
// for the heuristic.
func (f *Finder) markGoal(b mapdata.Point) (int32, bool) {
	found := false
	f.entryCells(b, func(i int32) { f.goal[i], found = f.gen, true })
	c, r := f.mesh.g.CellOf(b)
	return int32(r*f.mesh.g.Cols() + c), found
}
