package check

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// ISS-273⑤ (总指挥裁决 2026-12-08, widened the same day): a region exit
// lands the player on its arrival_point_id outside the trigger circle of
// every exit of the destination map, the counterpart exit back included:
// the distance from the landing point to each circle must be above 0. The
// landing point is the spawn point's centre (the handoff lands there,
// world bindExit); a trigger circle is the GATE marker's circle with its
// edge inside (scene.exitAt), so the centre must lie strictly farther than
// the radius. Points or markers that do not resolve are left to the
// arrival and map reference checks.

// checkPortalLandings reports every portal whose landing point lies in or
// on the trigger circle of an exit of its destination map.
func checkPortalLandings(c *Context) []Finding {
	portals := c.rows("world/portals")
	var out []Finding
	for _, p := range portals {
		to := str(p.Data, "destination_map_id")
		m, ok := c.Maps.Map(to)
		if !ok {
			continue
		}
		point := str(p.Data, "arrival_point_id")
		land, ok := m.Circle(point)
		if !ok {
			continue
		}
		for _, q := range exitsOn(portals, to) {
			gate := str(q.Data, "gate_marker_id")
			g, ok := m.Circle(gate)
			if !ok {
				continue
			}
			dx, dy := land.X-g.X, land.Y-g.Y
			if dx*dx+dy*dy <= g.R*g.R {
				out = append(out, fail(ExtraPortal, p, "/arrival_point_id",
					"arrival point %s of portal %s lies inside the trigger circle of exit %s (gate %s, radius %d mm) on map %s; it must lie outside every exit circle",
					point, rowID(p), rowID(q), gate, g.R, to))
			}
		}
	}
	return out
}

// exitsOn are the portals whose exit is on map m.
func exitsOn(portals []gamedata.Row, m string) []gamedata.Row {
	var out []gamedata.Row
	for _, q := range portals {
		if str(q.Data, "map_id") == m {
			out = append(out, q)
		}
	}
	return out
}
