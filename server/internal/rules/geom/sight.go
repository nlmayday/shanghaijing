package geom

// Line of sight for skills (skills.line_of_sight, 总指挥 2026-12-26): only
// map blockers hide, units never do. A wall hides when it shares any point
// with the closed sight line — crossing it, grazing a corner, running
// along an edge or ending on it — the same boundary-blocks rule as a step
// (data/maps/README.md §4.5), so sight and movement read one edge table
// identically. Pure integer millimetres, symmetric in a and b.

// SightCut reports whether wall cd cuts the sight line ab.
func SightCut(a, b, c, d Pt) bool { return SegmentsTouch(a, b, c, d) }

// SightBlocked reports whether any of walls cuts the sight line ab. It
// does not allocate.
func SightBlocked(a, b Pt, walls []Seg) bool {
	for i := range walls {
		if SightCut(a, b, walls[i].A, walls[i].B) {
			return true
		}
	}
	return false
}
