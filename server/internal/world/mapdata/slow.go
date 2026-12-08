package mapdata

import "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// SlowZone is a server-judged slow area (P2-A14, 黑水泽深泽区): its effect
// is the world/hazard_zones row HazardID names; the shape stays inside the
// Map.
type SlowZone struct {
	ID       string
	HazardID string
}

type slowShape struct {
	zone    SlowZone
	circle  bool
	center  Point
	radius  int64
	polygon []Point
}

func (s *slowShape) contains(p Point) bool {
	if s.circle {
		return geom.InCircle(s.center, s.radius, p)
	}
	return geom.InsideOrOn(s.polygon, p)
}

// SlowZones lists the slow zones in source order.
func (m *Map) SlowZones() []SlowZone {
	out := make([]SlowZone, len(m.slow))
	for i, s := range m.slow {
		out[i] = s.zone
	}
	return out
}

// SlowZoneAt returns the first slow zone (source order) containing p,
// boundary included. It does not allocate.
func (m *Map) SlowZoneAt(p Point) (SlowZone, bool) {
	for i := range m.slow {
		if m.slow[i].contains(p) {
			return m.slow[i].zone, true
		}
	}
	return SlowZone{}, false
}
