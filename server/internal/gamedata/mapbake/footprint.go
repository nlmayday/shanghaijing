package mapbake

import rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// Footprint objects occupy ground with a building body, so they must leave
// play space free (docs/architecture/world-projection.md §4: extraction
// channel circles, NPC stands and landing points are not to be covered by a
// building body). Only enabled objects take part (DEC-2026-111④); circles
// that merely touch do not overlap. The kinds are listed in
// data/maps/README.md §2.5.

// footprintMarkers are the marker types that occupy ground. A boss arena
// (BOSS_ARENA) is a fight area, not a building body: it is an area marker
// like an elite spot and holds the boss spawn circles (ISS-337⑥).
var footprintMarkers = map[string]bool{"LANDMARK": true, "TRIBULATION": true}

// playSpaceMarkers are the marker types whose circle is play space.
var playSpaceMarkers = map[string]bool{ExtractionMarker: true, "NPC": true}

type namedCircle struct {
	id string
	c  Circle
}

func circlesOverlap(a, b Circle) bool {
	sum := a.R + b.R
	return rgeom.Dist2(a.C, b.C) < sum*sum
}

// footprints: no enabled footprint overlaps play space or another footprint.
func (c *checker) footprints() {
	var feet, play []namedCircle
	for _, mk := range c.m.Markers {
		switch {
		case !mk.Enabled:
		case footprintMarkers[mk.Type]:
			feet = append(feet, namedCircle{mk.ID, mk.Circle})
		case playSpaceMarkers[mk.Type]:
			play = append(play, namedCircle{mk.ID, mk.Circle})
		}
	}
	if len(feet) == 0 {
		return
	}
	for _, s := range c.m.SpawnCircles {
		if s.Enabled && !s.Band { // a band circle is drawn only; its points are play space (ISS-371c)
			play = append(play, namedCircle{s.ID, s.Circle})
		}
	}
	for _, s := range append(append([]Spot(nil), c.m.SpawnPoints...), c.m.RespawnPoints...) {
		play = append(play, namedCircle{s.ID, s.Circle})
	}
	for i, f := range feet {
		for _, p := range play {
			if circlesOverlap(f.c, p.c) {
				c.add(CheckFootprint, f.id, "footprint overlaps play space %s", p.id)
			}
		}
		for _, g := range feet[i+1:] {
			if circlesOverlap(f.c, g.c) {
				c.add(CheckFootprint, f.id, "footprint overlaps footprint %s", g.id)
			}
		}
	}
}
