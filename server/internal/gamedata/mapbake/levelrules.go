package mapbake

import (
	"fmt"

	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Level-design checks of P2-D05 (03_content/10§2.1, §6, §7;
// 02_requirements/09§3.1, §4.2). Only enabled objects take part
// (DEC-2026-111④). The distances come from WORLD-MAP-RULES-V1 and run with
// the other distance rules; the cross-map exit pairing and the stage rule
// that keeps cave entrances, extraction points and tribulation platforms
// switched off are separate entry points, since one map alone cannot judge
// them.

// Check labels of the P2-D05 checks.
const (
	CheckGatePair    = "MAP-GATE-PAIR"    // a paired exit end is missing, not a GATE, disabled or outside its map
	CheckGateGap     = "MAP-GATE-GAP"     // exit circle too close to a spawn circle, elite spot or boss arena
	CheckSlowZone    = "MAP-SLOW-ZONE"    // slow zone meets a blocker or covers an exit or landmark
	CheckEliteSafe   = "MAP-ELITE-SAFE"   // elite spot or boss arena too close to a safe zone
	CheckEliteSpread = "MAP-ELITE-SPREAD" // two elite spots too close
	CheckNPCStand    = "MAP-NPC-STAND"    // NPC stand in a blocker or too close to another
	CheckStageOff    = "MAP-STAGE-OFF"    // a marker type this stage only records is enabled
)

// Marker types the P2-D05 checks read.
const (
	GateMarker      = "GATE"
	EliteMarker     = "ELITE"
	BossArenaMarker = "BOSS_ARENA"
	NPCMarker       = "NPC"
	LandmarkMarker  = "LANDMARK"
)

// StageInactiveMarkers are the marker types P2 only records with a
// position (cave entrances, extraction points, tribulation platforms;
// docs/tasks/P2/D.md P2-D05).
var StageInactiveMarkers = []string{"CAVE_ENTRANCE", ExtractionMarker, "TRIBULATION"}

// levelRules runs the P2-D05 checks of one map (distance rules on).
func (c *checker) levelRules(g *geom, gr *grid, label []int, r Rules) {
	c.gateGap(r.GateSpawnGapMM)
	c.eliteSafe(r.EliteSafeGapMM, r.EliteSpacingMM)
	c.npcStands(g, r.NPCSpacingMM)
	c.slowZones()
	c.markerCampPaths(g, gr, label)
}

func (c *checker) enabledMarkers(types ...string) []Marker {
	var out []Marker
	for _, mk := range c.m.Markers {
		if !mk.Enabled {
			continue
		}
		for _, t := range types {
			if mk.Type == t {
				out = append(out, mk)
				break
			}
		}
	}
	return out
}

// circleGap reports whether two circles' edges are at least gap apart.
func circleGap(a, b Circle, gap int64) bool {
	sum := a.R + b.R + gap
	return rgeom.Dist2(a.C, b.C) >= sum*sum
}

// clearOfZone reports whether circle c's edge is at least gap from the
// zone's edge and outside it.
func clearOfZone(c Circle, z Shape, gap int64) bool {
	if z.Circle != nil {
		return circleGap(c, *z.Circle, gap)
	}
	return rgeom.PolyDistAtLeast(z.Polygon, c.C, c.R+gap)
}

// gateGap: every exit circle edge keeps gap from every spawn circle (band
// circles are drawn only, ISS-371c), elite spot and boss arena edge
// (03_content/10§2.1).
func (c *checker) gateGap(gap int64) {
	var others []namedCircle
	for _, s := range c.m.SpawnCircles {
		if s.Enabled && !s.Band {
			others = append(others, namedCircle{s.ID, s.Circle})
		}
	}
	for _, mk := range c.enabledMarkers(EliteMarker, BossArenaMarker) {
		others = append(others, namedCircle{mk.ID, mk.Circle})
	}
	for _, g := range c.enabledMarkers(GateMarker) {
		for _, o := range others {
			if !circleGap(g.Circle, o.c, gap) {
				c.add(CheckGateGap, g.ID, "edge is closer than %d mm to %s", gap, o.id)
			}
		}
	}
}

// eliteSafe: every elite spot and boss arena edge keeps gap from every safe
// zone edge (02_requirements/09§3.1, 03_content/10§7 item 7); two elite
// spot centres are at least spacing apart (09§3.1).
func (c *checker) eliteSafe(gap, spacing int64) {
	for _, mk := range c.enabledMarkers(EliteMarker, BossArenaMarker) {
		for _, z := range c.m.SafeZones {
			if !clearOfZone(mk.Circle, z.Shape, gap) {
				c.add(CheckEliteSafe, mk.ID, "edge is closer than %d mm to safe zone %s", gap, z.ID)
			}
		}
	}
	elites := c.enabledMarkers(EliteMarker)
	for i, a := range elites {
		for _, b := range elites[i+1:] {
			if rgeom.Dist2(a.Circle.C, b.Circle.C) < spacing*spacing {
				c.add(CheckEliteSpread, b.ID, "centre is closer than %d mm to elite spot %s", spacing, a.ID)
			}
		}
	}
}

// npcStands: every NPC stand centre is standable and at least spacing from
// every other stand centre (03_content/10§6, §3.6).
func (c *checker) npcStands(g *geom, spacing int64) {
	npcs := c.enabledMarkers(NPCMarker)
	for i, a := range npcs {
		if !g.standable(a.Circle.C) {
			c.add(CheckNPCStand, a.ID, "stand lies in a blocker")
		}
		for _, b := range npcs[i+1:] {
			if rgeom.Dist2(a.Circle.C, b.Circle.C) < spacing*spacing {
				c.add(CheckNPCStand, b.ID, "stand is closer than %d mm to %s", spacing, a.ID)
			}
		}
	}
}

// slowZones: a slow zone is walkable ground (03_content/10§3.2 深泽区,
// 02_requirements/09§4.2): it neither meets nor lies within a blocker; it
// covers no exit and no landmark (03_content/10§6).
func (c *checker) slowZones() {
	for _, z := range c.m.SlowZones {
		for _, b := range c.m.Blockers {
			if shapeMeetsPolygon(z.Shape, b.Polygon) {
				c.add(CheckSlowZone, z.ID, "meets blocker %s; a slow zone must be walkable", b.ID)
			}
		}
		for _, mk := range c.enabledMarkers(GateMarker, LandmarkMarker) {
			if shapeMeetsCircle(z.Shape, mk.Circle) {
				c.add(CheckSlowZone, z.ID, "covers %s %s", mk.Type, mk.ID)
			}
		}
	}
}

// shapeMeetsCircle reports whether the shape and the circle share a point.
func shapeMeetsCircle(s Shape, ci Circle) bool {
	if s.Circle != nil {
		return !circleGap(*s.Circle, ci, 1)
	}
	return !rgeom.PolyDistAtLeast(s.Polygon, ci.C, ci.R+1)
}

// shapeMeetsPolygon reports whether the shape and polygon poly share a
// point, boundaries included.
func shapeMeetsPolygon(s Shape, poly []Pt) bool {
	if s.Circle != nil {
		return rgeom.InsideOrOn(poly, s.Circle.C) || !rgeom.PolyDistAtLeast(poly, s.Circle.C, s.Circle.R+1)
	}
	return polygonsMeet(s.Polygon, poly)
}

func polygonsMeet(a, b []Pt) bool {
	if rgeom.InsideOrOn(b, a[0]) || rgeom.InsideOrOn(a, b[0]) {
		return true
	}
	for i, p := range a {
		for j, q := range b {
			if rgeom.SegmentsTouch(p, a[(i+1)%len(a)], q, b[(j+1)%len(b)]) {
				return true
			}
		}
	}
	return false
}

// markerCampPaths: every enabled exit, elite spot and boss arena centre is
// standable and walkable from a camp safe zone (03_content/10§7 item 9;
// P2-D05: camp to every pool, elite spot, boss arena and exit; pools are
// campPaths' part).
func (c *checker) markerCampPaths(g *geom, gr *grid, label []int) {
	targets := c.enabledMarkers(GateMarker, EliteMarker, BossArenaMarker)
	if len(targets) == 0 {
		return
	}
	camp, ok := c.campComponents(gr, label)
	for _, mk := range targets {
		switch {
		case !ok:
			c.add(CheckCampPath, mk.ID, "no camp safe zone: no safe zone holds a player spawn point")
		case !g.standable(mk.Circle.C):
			c.add(CheckCampPath, mk.ID, "centre lies in a blocker, so it cannot be walked to")
		case !meets(gr.entry(g, label, mk.Circle.C), camp):
			c.add(CheckCampPath, mk.ID, "no walkable path to a camp safe zone")
		}
	}
}

// Portal is one region exit row of world/portals: entering GateMarkerID on
// MapID lands on DestMapID.
type Portal struct{ ID, MapID, GateMarkerID, DestMapID string }

// PortalTable is the configuration table holding the region exits.
const PortalTable = "world/portals"

// PortalsFromRows reads the exit rows of world/portals.
func PortalsFromRows(rows []map[string]any) []Portal {
	out := make([]Portal, 0, len(rows))
	for _, r := range rows {
		s := func(k string) string { v, _ := r[k].(string); return v }
		out = append(out, Portal{ID: s("id"), MapID: s("map_id"), GateMarkerID: s("gate_marker_id"), DestMapID: s("destination_map_id")})
	}
	return out
}

// CheckGatePairs: every exit is one end of a pair (03_content/10§2.1, §7
// item 9): its map exists, its gate is an enabled GATE marker whose circle
// lies inside that map, and a portal leads back from the destination map.
// Issues name the portal.
func CheckGatePairs(maps map[string]*Map, portals []Portal) []Issue {
	back := map[[2]string]bool{}
	for _, p := range portals {
		back[[2]string{p.MapID, p.DestMapID}] = true
	}
	var out []Issue
	for _, p := range portals {
		if msg := gateEnd(maps, p); msg != "" {
			out = append(out, Issue{Check: CheckGatePair, Object: p.ID, Message: msg})
		}
		if _, ok := maps[p.DestMapID]; !ok {
			out = append(out, Issue{Check: CheckGatePair, Object: p.ID, Message: fmt.Sprintf("destination map %s has no source", p.DestMapID)})
		} else if !back[[2]string{p.DestMapID, p.MapID}] {
			out = append(out, Issue{Check: CheckGatePair, Object: p.ID,
				Message: fmt.Sprintf("no exit leads back from %s to %s", p.DestMapID, p.MapID)})
		}
	}
	return out
}

func gateEnd(maps map[string]*Map, p Portal) string {
	m, ok := maps[p.MapID]
	if !ok {
		return fmt.Sprintf("map %s has no source", p.MapID)
	}
	for _, mk := range m.Markers {
		if mk.ID != p.GateMarkerID {
			continue
		}
		c := &checker{m: m}
		switch {
		case mk.Type != GateMarker:
			return fmt.Sprintf("%s on %s is a %s marker, want %s", mk.ID, m.ID, mk.Type, GateMarker)
		case !mk.Enabled:
			return fmt.Sprintf("gate %s on %s is not enabled", mk.ID, m.ID)
		case !c.circleInMap(mk.Circle):
			return fmt.Sprintf("gate %s circle reaches outside map %s", mk.ID, m.ID)
		}
		return ""
	}
	return fmt.Sprintf("gate %s not found on map %s", p.GateMarkerID, p.MapID)
}

// CheckStageInactive: markers of the given types are recorded with a
// position but not enabled (P2-D05 for StageInactiveMarkers).
func CheckStageInactive(m *Map, types []string) []Issue {
	c := &checker{m: m}
	for _, mk := range c.enabledMarkers(types...) {
		c.add(CheckStageOff, mk.ID, "%s marker is enabled; this stage only records its position", mk.Type)
	}
	return c.issues
}
