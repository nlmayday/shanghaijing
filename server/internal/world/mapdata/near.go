package mapdata

import "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// NearSafeZone reports whether p lies in a safe zone or less than margin
// (mm) from one (spawn placement, P1-A13): a point exactly margin away is
// not near.
func (m *Map) NearSafeZone(p Point, margin int64) bool {
	for i := range m.safe {
		s := &m.safe[i]
		if s.circle {
			r := s.radius + margin
			if geom.Dist2(p, s.center) < r*r || geom.InCircle(s.center, s.radius, p) {
				return true
			}
			continue
		}
		if geom.InsideOrOn(s.polygon, p) {
			return true
		}
		for j := range s.polygon {
			a, b := s.polygon[j], s.polygon[(j+1)%len(s.polygon)]
			if !geom.SegDistAtLeast(p, a, b, margin) {
				return true
			}
		}
	}
	return false
}
