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
	for start, w := range gr.walk {
		if !w || label[start] >= 0 {
			continue
		}
		label[start] = next
		queue := []int{start}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nb := range gr.neighbours(cur) {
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

func (gr *grid) neighbours(i int) []int {
	c, r := i%gr.cols, i/gr.cols
	var out []int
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

// entry lists the components a standable point can step into: its own cell
// when walkable, otherwise any walkable neighbour cell whose centre it
// reaches in a straight unblocked line (a point beside a slanted edge may sit
// in a blocked cell).
func (gr *grid) entry(g *geom, label []int, p Pt) map[int]bool {
	out := map[int]bool{}
	c, r := int(min(p.X/cellMM, int64(gr.cols-1))), int(min(p.Y/cellMM, int64(gr.rows-1)))
	if gr.ok(c, r) {
		out[label[r*gr.cols+c]] = true
		return out
	}
	for dr := -1; dr <= 1; dr++ {
		for dc := -1; dc <= 1; dc++ {
			if gr.ok(c+dc, r+dr) && !g.blocked(p, cellCentre(c+dc, r+dr)) {
				out[label[(r+dr)*gr.cols+c+dc]] = true
			}
		}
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

// reach: every respawn point, further spawn point and enabled spawn circle
// is reachable from the first spawn point; every enabled spawn circle has a
// path to a camp safe zone (a safe zone holding a player spawn point).
func (c *checker) reach(g *geom, gr *grid) {
	if len(c.m.SpawnPoints) == 0 {
		return
	}
	label := gr.components()
	origin := c.m.SpawnPoints[0]
	from := gr.entry(g, label, origin.Circle.C)
	reached := func(id string, p Pt) {
		if g.standable(p) && !meets(gr.entry(g, label, p), from) {
			c.add(CheckReach, id, "unreachable from spawn point %s", origin.ID)
		}
	}
	for _, s := range c.m.SpawnPoints[1:] {
		reached(s.ID, s.Circle.C)
	}
	for _, s := range c.m.RespawnPoints {
		reached(s.ID, s.Circle.C)
	}
	for _, s := range c.m.SpawnCircles {
		if s.Enabled {
			reached(s.ID, s.Circle.C)
		}
	}
	c.campPaths(g, gr, label)
}

func (c *checker) campPaths(g *geom, gr *grid, label []int) {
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
	for _, s := range c.m.SpawnCircles {
		switch {
		case !s.Enabled || !g.standable(s.Circle.C):
		case len(camps) == 0:
			c.add(CheckCampPath, s.ID, "no camp safe zone: no safe zone holds a player spawn point")
		case !meets(gr.entry(g, label, s.Circle.C), campComps):
			c.add(CheckCampPath, s.ID, "no walkable path to a camp safe zone")
		}
	}
}
