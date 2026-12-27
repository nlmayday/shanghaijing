package mapbake

import (
	"math"
	"testing"
)

// P2-S07e (ISS-333⑧, controller ruling 2026-12-25): the six chapter-1
// interaction points of w01 are enabled, each near its story place
// (MQ102: its foxfire event point; MQ106: the old shrine 古祠), 3-8 m off
// the nearest main loop route, clear of every fixed spawn point (a player
// standing at the edge of the point's circle does not stand on a spawn
// point) and off the centre half of every spawn band.

const (
	interactRouteMinMM = 3000
	interactRouteMaxMM = 8000
	interactStoryMaxMM = 20_000
	interactSpawnGapMM = 1000
)

var w01Interacts = map[string]string{
	"int_qh_mq102_1": "ev_qh_foxfire_1",
	"int_qh_mq102_2": "ev_qh_foxfire_2",
	"int_qh_mq102_3": "ev_qh_foxfire_3",
	"int_qh_mq106_1": "lm_qh_guci",
	"int_qh_mq106_2": "lm_qh_guci",
	"int_qh_mq106_3": "lm_qh_guci",
}

func TestW01ChapterOneInteractPoints(t *testing.T) {
	m := w01Map(t)
	marks := map[string]Marker{}
	for _, mk := range m.Markers {
		marks[mk.ID] = mk
	}
	for id, story := range w01Interacts {
		mk, ok := marks[id]
		if !ok || mk.Type != "INTERACT" || !mk.Enabled {
			t.Errorf("%s: %+v (found %v), want an enabled INTERACT marker", id, mk, ok)
			continue
		}
		checkInteractPlace(t, m, mk, marks[story])
	}
	if lm := marks["lm_qh_duanwei"]; !lm.Enabled {
		t.Errorf("lm_qh_duanwei disabled: MQ103's VISIT has no landmark to walk into")
	}
}

func checkInteractPlace(t *testing.T, m *Map, mk, story Marker) {
	t.Helper()
	checkInteractPlaceWithin(t, m, mk, story, interactStoryMaxMM)
}

// checkInteractPlaceWithin is checkInteractPlace with a story-place cap
// other than the default 20 m (only SQ102's shrine group, ISS-364).
func checkInteractPlaceWithin(t *testing.T, m *Map, mk, story Marker, storyMaxMM int64) {
	t.Helper()
	c := mk.Circle.C
	if d := ptDist(c, story.Circle.C); d > storyMaxMM {
		t.Errorf("%s: %d mm from its story place %s, want ≤ %d", mk.ID, d, story.ID, storyMaxMM)
	}
	if d := nearestMainLoop(m, c); d < interactRouteMinMM || d > interactRouteMaxMM {
		t.Errorf("%s: %d mm from the main loop, want %d-%d", mk.ID, d, interactRouteMinMM, interactRouteMaxMM)
	}
	for _, sp := range m.SpawnCircles {
		need := sp.Circle.R + mk.Circle.R + interactSpawnGapMM
		if sp.Circle.R <= bandPointRMM && ptDist(c, sp.Circle.C) < need {
			t.Errorf("%s: on spawn point %s", mk.ID, sp.ID)
		}
		if sp.Circle.R > bandPointRMM && ptDist(c, sp.Circle.C) < sp.Circle.R/2 {
			t.Errorf("%s: on the centre of spawn band %s", mk.ID, sp.ID)
		}
	}
}

// nearestMainLoop is the distance from p to the nearest enabled main loop
// route segment, in mm.
func nearestMainLoop(m *Map, p Pt) int64 {
	best := int64(-1)
	for _, r := range m.Routes {
		if !r.Enabled || r.Type != MainLoopRoute {
			continue
		}
		for i := 0; i+1 < len(r.Points); i++ {
			if d := segDist(p, r.Points[i], r.Points[i+1]); best < 0 || d < best {
				best = d
			}
		}
	}
	return best
}

func ptDist(a, b Pt) int64 {
	return int64(math.Round(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))))
}

// segDist is the distance from p to segment ab, in mm.
func segDist(p, a, b Pt) int64 {
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	l2 := dx*dx + dy*dy
	u := 0.0
	if l2 > 0 {
		u = math.Max(0, math.Min(1, (float64(p.X-a.X)*dx+float64(p.Y-a.Y)*dy)/l2))
	}
	return int64(math.Round(math.Hypot(float64(a.X)+u*dx-float64(p.X), float64(a.Y)+u*dy-float64(p.Y))))
}
