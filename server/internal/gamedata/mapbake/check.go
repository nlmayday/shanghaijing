package mapbake

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// minZoomHundredths is the scene-zoom floor of world-projection.md §2 (0.6)
// in hundredths; zoom is written with at most two decimals (README §3).
const minZoomHundredths = 60

// Check runs every check a map must pass before it is baked. Geometry
// problems stop the later checks, which assume valid polygons.
func Check(m *Map, r Rules) []Issue { return check(&layout{m: m}, r) }

func check(l *layout, r Rules) []Issue {
	c := &checker{m: l.m}
	c.geometry()
	c.camera()
	c.probeNames()
	if len(c.issues) > 0 {
		return c.issues
	}
	g, gr := l.geomGrid()
	c.points(g)
	c.pointGround(g)
	c.footprints()
	label := c.reach(g, gr)
	if r.Distance {
		c.spawnSafeGap(r.SpawnSafeGapMM, r.TutorialSpawnSafeGapMM)
		c.blockerLoopGap(r.BlockerLoopGapMM)
		c.walkTimes(g, gr, r)
		c.levelRules(g, gr, label, r)
	}
	return c.issues
}

type checker struct {
	m      *Map
	issues []Issue
}

func (c *checker) add(check, obj, format string, args ...any) {
	c.issues = append(c.issues, Issue{Check: check, Object: obj, Message: fmt.Sprintf(format, args...)})
}

func (c *checker) inMap(p Pt) bool {
	return p.X >= 0 && p.Y >= 0 && p.X <= c.m.Size.X && p.Y <= c.m.Size.Y
}

func (c *checker) circleInMap(ci Circle) bool {
	return c.inMap(pt(ci.C.X-ci.R, ci.C.Y-ci.R)) && c.inMap(pt(ci.C.X+ci.R, ci.C.Y+ci.R))
}

// geometry: polygons are simple and closed, every vertex, circle and point
// lies within the map.
func (c *checker) geometry() {
	for _, b := range c.m.Blockers {
		c.polygon(CheckGeometry, b.ID, b.Polygon)
	}
	for _, z := range c.m.SafeZones {
		c.shape(CheckGeometry, z.ID, z.Shape)
	}
	for _, z := range c.m.CameraZones {
		c.shape(CheckCamera, z.ID, z.Shape)
	}
	for _, r := range c.m.Routes {
		for i, p := range r.Points {
			if !c.inMap(p) {
				c.add(CheckGeometry, r.ID, "point %d (%d, %d) mm is outside the map", i, p.X, p.Y)
			}
		}
	}
	c.ground()
	type spot struct {
		id string
		p  Pt
	}
	var spots []spot
	for _, s := range append(append([]Spot(nil), c.m.SpawnPoints...), c.m.RespawnPoints...) {
		spots = append(spots, spot{s.ID, s.Circle.C})
	}
	for _, s := range c.m.SpawnCircles {
		spots = append(spots, spot{s.ID, s.Circle.C})
	}
	for _, mk := range c.m.Markers {
		spots = append(spots, spot{mk.ID, mk.Circle.C})
	}
	for _, s := range spots {
		if !c.inMap(s.p) {
			c.add(CheckGeometry, s.id, "centre (%d, %d) mm is outside the map", s.p.X, s.p.Y)
		}
	}
}

// ground: the ground layer's polygons are simple and every polygon vertex and
// path point lies within the map (DEC-2026-149). Material and width are
// checked at parse time.
func (c *checker) ground() {
	g := c.m.Ground
	if g == nil {
		return
	}
	for _, a := range g.Areas {
		c.polygon(CheckGround, "ground", a.Polygon)
	}
	for i, pa := range g.Paths {
		for j, p := range pa.Points {
			if !c.inMap(p) {
				c.add(CheckGround, "ground", "path %d point %d (%d, %d) mm is outside the map", i, j, p.X, p.Y)
			}
		}
	}
}

func (c *checker) shape(check, id string, s Shape) {
	if s.Circle != nil {
		if !c.circleInMap(*s.Circle) {
			c.add(check, id, "circle reaches outside the map")
		}
		return
	}
	c.polygon(check, id, s.Polygon)
}

// polygon reports an unclosed (fewer than three vertices, repeated first
// vertex, repeated vertices, zero area), self-intersecting or out-of-map
// polygon.
func (c *checker) polygon(check, id string, poly []Pt) {
	n := len(poly)
	for i, p := range poly {
		if !c.inMap(p) {
			c.add(check, id, "vertex %d (%d, %d) mm is outside the map", i, p.X, p.Y)
		}
	}
	switch {
	case n < 3:
		c.add(check, id, "polygon is not closed: %d vertices, need at least 3", n)
		return
	case poly[0] == poly[n-1]:
		c.add(check, id, "polygon repeats its first vertex at the end (it closes itself; do not repeat it)")
		return
	}
	for i := range poly {
		if poly[i] == poly[(i+1)%n] {
			c.add(check, id, "polygon is not closed: vertices %d and %d coincide", i, (i+1)%n)
			return
		}
	}
	if rgeom.Area2(poly) == 0 {
		c.add(check, id, "polygon is not closed: it has zero area")
		return
	}
	if i, j, ok := selfIntersection(poly); ok {
		c.add(check, id, "polygon intersects itself: edges %d and %d", i, j)
	}
}

// selfIntersection finds two edges that cross, touch or fold back.
func selfIntersection(poly []Pt) (int, int, bool) {
	n := len(poly)
	for i := 0; i < n; i++ {
		a, b := poly[i], poly[(i+1)%n]
		for j := i + 1; j < n; j++ {
			cc, d := poly[j], poly[(j+1)%n]
			switch {
			case j == i+1: // shares b: folds back when c-b points back along a-b
				if rgeom.Cross(a, b, d) == 0 && rgeom.Dot(rgeom.Sub(b, a), rgeom.Sub(d, b)) < 0 {
					return i, j, true
				}
			case i == 0 && j == n-1: // shares a
				if rgeom.Cross(cc, a, b) == 0 && rgeom.Dot(rgeom.Sub(a, cc), rgeom.Sub(b, a)) < 0 {
					return i, j, true
				}
			default:
				if rgeom.SegmentsTouch(a, b, cc, d) {
					return i, j, true
				}
			}
		}
	}
	return 0, 0, false
}

// probeNames: probe segment names are unique within the map (they key the
// probe comparisons of README §5).
func (c *checker) probeNames() {
	seen := map[string]bool{}
	for _, s := range c.m.ProbeSegments {
		if seen[s.Name] {
			c.add(CheckProbe, s.Name, "probe segment name repeats")
		}
		seen[s.Name] = true
	}
}

func (c *checker) camera() {
	if c.m.CameraZoom != nil && !zoomOK(c.m.CameraZoom) {
		c.add(CheckCamera, "", "camera_zoom %v is below 0.6 or has more than two decimals", c.m.CameraZoom)
	}
	for _, z := range c.m.CameraZones {
		if !zoomOK(z.Zoom) {
			c.add(CheckCamera, z.ID, "zoom %v is below 0.6 or has more than two decimals", z.Zoom)
		}
	}
}

func zoomOK(v any) bool {
	switch x := v.(type) {
	case int64:
		return x*100 >= minZoomHundredths
	case yamlx.Decimal:
		whole, frac, _ := strings.Cut(string(x), ".")
		if strings.HasPrefix(whole, "-") || len(frac) > 2 {
			return false
		}
		var w, f int64
		if _, err := fmt.Sscan(whole, &w); err != nil {
			return false
		}
		if frac != "" {
			if _, err := fmt.Sscan((frac + "0")[:2], &f); err != nil {
				return false
			}
		}
		return w*100+f >= minZoomHundredths
	}
	return false
}

// points: player spawn and respawn points and enabled spawn circle centres
// are standable (README §4.5: not inside a blocker nor on its boundary).
func (c *checker) points(g *geom) {
	for _, s := range append(append([]Spot(nil), c.m.SpawnPoints...), c.m.RespawnPoints...) {
		if !g.standable(s.Circle.C) {
			c.add(CheckPoint, s.ID, "point lies in a blocker")
		}
	}
	for _, s := range c.m.SpawnCircles {
		if s.Enabled && !g.standable(s.Circle.C) {
			c.add(CheckPoint, s.ID, "spawn circle centre lies in a blocker")
		}
	}
}

// spawnSafeGap: every enabled spawn circle edge keeps gap from every safe
// zone edge (03_content/10§6, §7 item 7); dev-only circles (the dev
// training spot) too (ISS-304). A tutorial circle keeps tutorialGap
// instead (ISS-330, controller 2026-12-25: 14§7.2 puts the tutorial fox
// near the start).
func (c *checker) spawnSafeGap(gap, tutorialGap int64) {
	for _, s := range c.m.SpawnCircles {
		if !s.Enabled || s.Band { // a band circle is drawn only; its points keep the gap (ISS-371c)
			continue
		}
		need := s.Circle.R + gap
		if s.Tutorial {
			need = s.Circle.R + tutorialGap
		}
		for _, z := range c.m.SafeZones {
			ok := false
			if z.Shape.Circle != nil {
				sum := need + z.Shape.Circle.R
				ok = rgeom.Dist2(s.Circle.C, z.Shape.Circle.C) >= sum*sum
			} else {
				ok = rgeom.PolyDistAtLeast(z.Shape.Polygon, s.Circle.C, need)
			}
			if !ok {
				c.add(CheckSpawnSafe, s.ID, "edge is closer than %d mm to safe zone %s", gap, z.ID)
			}
		}
	}
}

// blockerLoopGap: every blocker keeps gap from every enabled main loop
// route (03_content/10§6).
func (c *checker) blockerLoopGap(gap int64) {
	for _, b := range c.m.Blockers {
		for _, r := range c.m.Routes {
			if r.Enabled && r.Type == MainLoopRoute && !routeClear(b.Polygon, r.Points, gap) {
				c.add(CheckBlockerLoop, b.ID, "closer than %d mm to main loop route %s", gap, r.ID)
			}
		}
	}
}

func routeClear(poly, route []Pt, gap int64) bool {
	for _, p := range route {
		if rgeom.InsideOrOn(poly, p) {
			return false
		}
	}
	for i := 0; i+1 < len(route); i++ {
		for j, a := range poly {
			if !rgeom.SegSegDistAtLeast(route[i], route[i+1], a, poly[(j+1)%len(poly)], gap) {
				return false
			}
		}
	}
	return true
}
