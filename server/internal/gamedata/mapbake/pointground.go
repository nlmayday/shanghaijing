package mapbake

import rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// CheckPointWalkable: a point the game puts players, monsters or NPCs on
// stands on walkable ground (P2-D05 walkthrough, 总指挥 2026-12-30).
const CheckPointWalkable = "MAP-POINT-WALKABLE"

// unstandableGround is the ground paint nobody stands on: deep water
// (w02 深水) and magma (w03, only ever inside a blocker). The ground layer
// is client-only (README §3.1), so the walk grid does not see it; this
// check keeps gameplay points off it.
var unstandableGround = map[string]bool{"deep": true, "magma": true}

// paintAt is the ground material painted at p: the default, then areas,
// then paths in list order, the later on top (README §3.1); a map without
// a ground layer is DefaultGround everywhere.
func paintAt(g *Ground, p Pt) string {
	if g == nil {
		return DefaultGround
	}
	m := g.Default
	for _, a := range g.Areas {
		if len(a.Polygon) >= 3 && rgeom.InsideOrOn(a.Polygon, p) {
			m = a.Material
		}
	}
	for _, path := range g.Paths {
		if rgeom.NearPolyline(p, path.Points, path.Width/2) {
			m = path.Material
		}
	}
	return m
}

// pointGround checks player spawn and respawn points, enabled spawn circle
// centres, and enabled elite spots, boss arenas and NPC stands: none on
// unstandable ground; elite spots and boss arenas also not in a blocker
// (the others' blocker checks are MAP-POINT and MAP-NPC-STAND).
func (c *checker) pointGround(g *geom) {
	ground := func(id string, p Pt) {
		if mat := paintAt(c.m.Ground, p); unstandableGround[mat] {
			c.add(CheckPointWalkable, id, "stands on %s ground", mat)
		}
	}
	for _, s := range append(append([]Spot(nil), c.m.SpawnPoints...), c.m.RespawnPoints...) {
		ground(s.ID, s.Circle.C)
	}
	for _, s := range c.m.SpawnCircles {
		if s.Enabled {
			ground(s.ID, s.Circle.C)
		}
	}
	for _, mk := range c.m.Markers {
		if !mk.Enabled {
			continue
		}
		switch mk.Type {
		case EliteMarker, BossArenaMarker:
			if !g.standable(mk.Circle.C) {
				c.add(CheckPointWalkable, mk.ID, "lies in a blocker")
			}
			ground(mk.ID, mk.Circle.C)
		case NPCMarker:
			ground(mk.ID, mk.Circle.C)
		}
	}
}
