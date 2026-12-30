package mapbake

// Reachability on the navigation grid (README §4.3: the grid is for path
// finding). Cells connect to their eight neighbours; a diagonal step needs
// both orthogonal neighbours walkable, so paths never cut a blocked corner.

// components labels connected walkable cells; blocked cells get -1.
func (gr *grid) components() []int {
	label := make([]int, len(gr.walk))
	for i := range label {
		label[i] = -1
	}
	next := 0
	var queue []int
	nbs := make([]int, 0, 8)
	for start, w := range gr.walk {
		if !w || label[start] >= 0 {
			continue
		}
		label[start] = next
		queue = append(queue[:0], start)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			nbs = gr.neighbours(nbs[:0], cur)
			for _, nb := range nbs {
				if label[nb] < 0 {
					label[nb] = next
					queue = append(queue, nb)
				}
			}
		}
		next++
	}
	return label
}

func (gr *grid) ok(c, r int) bool {
	return c >= 0 && r >= 0 && c < gr.cols && r < gr.rows && gr.walk[r*gr.cols+c]
}

// neighbours appends the cells one step from i to out and returns it; callers
// pass a reused buffer so the searches over ~200 000 cells do not allocate a
// slice per cell.
func (gr *grid) neighbours(out []int, i int) []int {
	c, r := i%gr.cols, i/gr.cols
	for dr := -1; dr <= 1; dr++ {
		for dc := -1; dc <= 1; dc++ {
			if (dc == 0 && dr == 0) || !gr.ok(c+dc, r+dr) {
				continue
			}
			if dc != 0 && dr != 0 && (!gr.ok(c+dc, r) || !gr.ok(c, r+dr)) {
				continue
			}
			out = append(out, (r+dr)*gr.cols+c+dc)
		}
	}
	return out
}

// entryCells lists the walkable cells a standable point can step into: its
// own cell when walkable, otherwise any walkable neighbour cell whose centre
// it reaches in a straight unblocked line (a point beside a slanted edge may
// sit in a blocked cell).
func (gr *grid) entryCells(g *geom, p Pt) []int {
	c, r := int(min(p.X/cellMM, int64(gr.cols-1))), int(min(p.Y/cellMM, int64(gr.rows-1)))
	if gr.ok(c, r) {
		return []int{r*gr.cols + c}
	}
	var out []int
	for dr := -1; dr <= 1; dr++ {
		for dc := -1; dc <= 1; dc++ {
			if gr.ok(c+dc, r+dr) && !g.blocked(p, cellCentre(c+dc, r+dr)) {
				out = append(out, (r+dr)*gr.cols+c+dc)
			}
		}
	}
	return out
}

// entry lists the components of the cells entryCells finds.
func (gr *grid) entry(g *geom, label []int, p Pt) map[int]bool {
	out := map[int]bool{}
	for _, i := range gr.entryCells(g, p) {
		out[label[i]] = true
	}
	return out
}

func meets(a, b map[int]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

// reach (DEC-2026-111②): every two player spawn and respawn points reach
// each other on the grid, a failure naming both; every enabled spawn circle
// is reachable from a spawn point and has a path to a camp safe zone (a safe
// zone holding a player spawn point, DEC-2026-111③). Points that are not
// standable are already reported by points and skipped here.
// It returns the component labels for the later reach checks.
func (c *checker) reach(g *geom, gr *grid) []int {
	label := gr.components()
	type entered struct {
		id    string
		comps map[int]bool
	}
	var pts []entered
	fromSpawn := map[int]bool{}
	for i, s := range append(append([]Spot(nil), c.m.SpawnPoints...), c.m.RespawnPoints...) {
		if !g.standable(s.Circle.C) {
			continue
		}
		comps := gr.entry(g, label, s.Circle.C)
		pts = append(pts, entered{s.ID, comps})
		if i < len(c.m.SpawnPoints) {
			for k := range comps {
				fromSpawn[k] = true
			}
		}
	}
	for i := range pts {
		for j := i + 1; j < len(pts); j++ {
			if !meets(pts[i].comps, pts[j].comps) {
				c.add(CheckReach, pts[j].id, "%s and %s cannot reach each other", pts[i].id, pts[j].id)
			}
		}
	}
	for _, s := range c.m.SpawnCircles {
		if len(c.m.SpawnPoints) > 0 && s.Enabled && g.standable(s.Circle.C) && !meets(gr.entry(g, label, s.Circle.C), fromSpawn) {
			c.add(CheckReach, s.ID, "unreachable from every spawn point")
		}
	}
	c.campPaths(g, gr, label)
	return label
}

func (c *checker) campPaths(g *geom, gr *grid, label []int) {
	campComps, ok := c.campComponents(gr, label)
	for _, s := range c.m.SpawnCircles {
		switch {
		case !s.Enabled || !g.standable(s.Circle.C):
		case !ok:
			c.add(CheckCampPath, s.ID, "no camp safe zone: no safe zone holds a player spawn point")
		case !meets(gr.entry(g, label, s.Circle.C), campComps):
			c.add(CheckCampPath, s.ID, "no walkable path to a camp safe zone")
		}
	}
}

// campComponents are the grid components with a walkable cell centre in a
// camp safe zone (a safe zone holding a player spawn point,
// DEC-2026-111③); ok is false when the map has no camp.
func (c *checker) campComponents(gr *grid, label []int) (map[int]bool, bool) {
	var camps []SafeZone
	for _, z := range c.m.SafeZones {
		for _, s := range c.m.SpawnPoints {
			if shapeContains(z.Shape, s.Circle.C) {
				camps = append(camps, z)
				break
			}
		}
	}
	campComps := map[int]bool{}
	for i, w := range gr.walk {
		if !w {
			continue
		}
		centre := cellCentre(i%gr.cols, i/gr.cols)
		for _, z := range camps {
			if shapeContains(z.Shape, centre) {
				campComps[label[i]] = true
				break
			}
		}
	}
	return campComps, len(camps) > 0
}
