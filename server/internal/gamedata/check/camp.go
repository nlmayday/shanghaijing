package check

import (
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// ISS-274① (总指挥裁决 2026-12-09): world/maps.camp_point_id, when set,
// names a marker of the row's map source (any marker_type) whose centre
// lies inside one of the map's safe zones, boundary included. Part of
// CFG-X-MAP-REFS; a missing map source is reported by mapRow.

// campPoint checks one world/maps row's camp_point_id.
func (c *Context) campPoint(r gamedata.Row) []Finding {
	point := str(r.Data, "camp_point_id")
	if point == "" {
		return nil
	}
	m, ok := c.Maps.Map(str(r.Data, "map_id"))
	if !ok {
		return nil
	}
	kind, ok := m.Kind(point)
	switch {
	case !ok:
		return []Finding{fail(ExtraMapRefs, r, "/camp_point_id", "camp_point_id %s not found in %s", point, m.File)}
	case !strings.HasPrefix(kind, "markers/"):
		return []Finding{fail(ExtraMapRefs, r, "/camp_point_id", "camp_point_id %s is %s, it must be a marker", point, kind)}
	}
	at, _ := m.Circle(point)
	if !m.InSafeZone(at.X, at.Y) {
		return []Finding{fail(ExtraMapRefs, r, "/camp_point_id",
			"camp_point_id %s at (%s, %s) lies outside every safe zone of %s; the camp landing must be in a safe zone",
			point, metres(at.X), metres(at.Y), m.File)}
	}
	return nil
}
