package mapdata

// Grid is the navigation bitmap of data/maps/README.md §4.3: cell (c, r)
// covers [cell·c, cell·c+cell) × [cell·r, cell·r+cell) mm, row 0 at the
// south. It is for path finding only; standing and stepping are judged on
// the edge table (Map.Standable, Map.SegmentBlocked).
type Grid struct {
	cols, rows int
	cellMM     int64
	walk       []bool // r*cols + c
}

// Cols is the number of cells west to east.
func (g *Grid) Cols() int { return g.cols }

// Rows is the number of cells south to north.
func (g *Grid) Rows() int { return g.rows }

// CellMM is the cell side in millimetres.
func (g *Grid) CellMM() int64 { return g.cellMM }

// Walkable reports whether cell (c, r) exists and is walkable.
func (g *Grid) Walkable(c, r int) bool {
	return c >= 0 && r >= 0 && c < g.cols && r < g.rows && g.walk[r*g.cols+c]
}

// Centre is the centre of cell (c, r).
func (g *Grid) Centre(c, r int) Point {
	return Point{int64(c)*g.cellMM + g.cellMM/2, int64(r)*g.cellMM + g.cellMM/2}
}

// CellOf is the cell containing p, clamped to the grid (the north and east
// map edges belong to the last row and column).
func (g *Grid) CellOf(p Point) (c, r int) {
	c = min(max(int(p.X/g.cellMM), 0), g.cols-1)
	r = min(max(int(p.Y/g.cellMM), 0), g.rows-1)
	return c, r
}
