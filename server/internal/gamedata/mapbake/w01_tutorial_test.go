package mapbake

import (
	"math"
	"testing"

	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ISS-330 (controller 2026-12-25): the tutorial fox point of w01. Design
// 02_requirements/14§7.2 row 2 wants the tutorial fox near the new
// character's start; the controller ruled one tutorial-only spawn circle
// 15–25 m from the new-character spawn and from the 青丘驿 respawn point,
// off every route and clear of the other spawn circles, with a LANDMARK
// marker of its own right beside it for the tutorial's WORLD highlight (an
// enabled LANDMARK is a footprint object and may not cover the circle).

const (
	tutorialPointID  = "sp_qh_tut_fox"
	tutorialMarkerID = "lm_qh_tut_fox"
	tutorialNearMM   = 15_000
	tutorialFarMM    = 25_000
	// tutorialRouteGapMM keeps the circle edge this far from every route
	// polyline (a route is a 3 m dirt road on the ground layer).
	tutorialRouteGapMM = 5_000
	// tutorialMarkerNearMM: the marker centre lies this close to the
	// circle centre (the foxes stand next to the highlight).
	tutorialMarkerNearMM = 4_000
)

// tutorialPool is the one w01 spawn_groups row tagged tutorial_only.
func tutorialPool(t *testing.T, m *Map) (w01Pool, map[string]any) {
	t.Helper()
	var found []w01Pool
	var row map[string]any
	pools := w01Pools(t, m)
	for _, r := range repoSnapshot(t).Rows("world/spawn_groups") {
		if r["map_id"] != "w01" || !hasTag(r, "tutorial_only") {
			continue
		}
		for _, p := range pools {
			if p.id == r["id"] {
				found, row = append(found, p), r
			}
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d tutorial_only pools on w01, want 1", len(found))
	}
	return found[0], row
}

func hasTag(r map[string]any, tag string) bool {
	tags, _ := r["tags"].([]any)
	for _, tg := range tags {
		if tg == tag {
			return true
		}
	}
	return false
}

func mustSpot(t *testing.T, spots []Spot, id string) Spot {
	t.Helper()
	for _, s := range spots {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no spot %s", id)
	return Spot{}
}

func distMM(a, b Pt) float64 { return math.Sqrt(float64(rgeom.Dist2(a, b))) }

func TestW01TutorialFoxPoint(t *testing.T) {
	m := solidMap(t, "w01") // camp props as blockers: the circle must be walkable around them
	p, row := tutorialPool(t, m)
	if len(p.circles) != 1 || p.circles[0].ID != tutorialPointID {
		t.Fatalf("tutorial pool %s circles %v, want the one circle %s", p.id, p.circles, tutorialPointID)
	}
	if p.alive < 3 || p.alive > 4 {
		t.Errorf("tutorial pool alive_limit %d, want 3–4 foxes", p.alive)
	}
	if p.devOnly {
		t.Errorf("tutorial pool must load in every environment, not dev only")
	}
	if mons, _ := row["monster_pool"].([]any); len(mons) != 1 || mons[0] != "m101_tut" {
		t.Errorf("tutorial pool monsters %v, want [m101_tut]", mons)
	}
	c := p.circles[0]
	if !c.Enabled || !c.Tutorial || c.DevOnly {
		t.Fatalf("circle %s enabled %v tutorial %v dev_only %v, want an enabled tutorial circle", c.ID, c.Enabled, c.Tutorial, c.DevOnly)
	}
	ci := c.Circle
	// Distance: the whole circle lies 15–25 m from both start points.
	for _, s := range []Spot{mustSpot(t, m.SpawnPoints, "spawn_qh"), mustSpot(t, m.RespawnPoints, "respawn_qh")} {
		d := distMM(ci.C, s.Circle.C)
		if d-float64(ci.R) < tutorialNearMM || d+float64(ci.R) > tutorialFarMM {
			t.Errorf("circle %s is %.0f mm (radius %d) from %s, want the whole circle 15–25 m away", c.ID, d, ci.R, s.ID)
		}
	}
	// Off every route.
	for _, r := range m.Routes {
		if !pointClearOfRoute(ci.C, r.Points, ci.R+tutorialRouteGapMM) {
			t.Errorf("circle %s is within %d mm of route %s", c.ID, tutorialRouteGapMM, r.ID)
		}
	}
	// Clear of every other spawn circle by m101's aggro radius: an idle
	// formal monster never notices a player fighting the tutorial foxes.
	aggro := monsterAggroMM(t, "m101")
	for _, o := range m.SpawnCircles {
		if o.ID == c.ID {
			continue
		}
		if lim := float64(ci.R + o.Circle.R + aggro); distMM(ci.C, o.Circle.C) <= lim {
			t.Errorf("circle %s overlaps spawn circle %s (closer than %.0f mm)", c.ID, o.ID, lim)
		}
	}
	// Outside the camp by the tutorial gap, on walkable ground.
	gap := formalRules(t).TutorialSpawnSafeGapMM
	if gap <= 0 {
		t.Fatalf("tutorial safe-zone gap %d", gap)
	}
	for _, z := range m.SafeZones {
		if !circleClearOfZone(ci, z.Shape, gap) {
			t.Errorf("circle %s is within %d mm of safe zone %s", c.ID, gap, z.ID)
		}
	}
	g := newGeom(m)
	for k := range 16 {
		a := 2 * math.Pi * float64(k) / 16
		q := Pt{X: ci.C.X + int64(math.Round(float64(ci.R)*math.Cos(a))), Y: ci.C.Y + int64(math.Round(float64(ci.R)*math.Sin(a)))}
		if !g.standable(ci.C) || !g.standable(q) {
			t.Errorf("circle %s is not wholly walkable (at %v)", c.ID, q)
			break
		}
	}
	// The tutorial WORLD highlight's marker sits on the circle.
	var mk *Marker
	for i := range m.Markers {
		if m.Markers[i].ID == tutorialMarkerID {
			mk = &m.Markers[i]
		}
	}
	if mk == nil {
		t.Fatalf("marker %s missing", tutorialMarkerID)
	}
	if mk.Type != "LANDMARK" || !mk.Enabled || mk.ArtID != "" || distMM(mk.Circle.C, ci.C) > tutorialMarkerNearMM {
		t.Errorf("marker %+v, want an enabled LANDMARK without art within %d mm of the circle centre %v", *mk, tutorialMarkerNearMM, ci.C)
	}
}

func monsterAggroMM(t *testing.T, id string) int64 {
	t.Helper()
	for _, r := range repoSnapshot(t).Rows("monster/monster_templates") {
		if r["id"] == id {
			a, _ := r["aggro_m"].(int64)
			if a <= 0 {
				t.Fatalf("%s aggro_m %v", id, r["aggro_m"])
			}
			return a * 1000
		}
	}
	t.Fatalf("monster %s missing", id)
	return 0
}

// A tutorial circle keeps only the tutorial gap from a safe zone; any other
// circle at the same place still fails the formal gap.
func TestTutorialCircleSafeGap(t *testing.T) {
	m := &Map{
		SafeZones:    []SafeZone{{ID: "safe", Shape: Shape{Circle: &Circle{C: Pt{X: 50_000, Y: 50_000}, R: 10_000}}}},
		SpawnCircles: []SpawnCircle{{ID: "tut", Circle: Circle{C: Pt{X: 50_000, Y: 66_000}, R: 2000}, Enabled: true, Tutorial: true}},
	}
	c := &checker{m: m}
	c.spawnSafeGap(18_000, 3000)
	if len(c.issues) != 0 {
		t.Fatalf("tutorial circle 4 m out refused with a 3 m tutorial gap: %v", c.issues)
	}
	m.SpawnCircles[0].Tutorial = false
	c = &checker{m: m}
	c.spawnSafeGap(18_000, 3000)
	if len(c.issues) != 1 {
		t.Fatalf("formal circle 4 m out accepted: %v", c.issues)
	}
	m.SpawnCircles[0].Tutorial = true
	m.SpawnCircles[0].Circle.C.Y = 63_000
	c = &checker{m: m}
	c.spawnSafeGap(18_000, 3000)
	if len(c.issues) != 1 {
		t.Fatalf("tutorial circle 1 m out accepted: %v", c.issues)
	}
}

// Tutorial step 3 (equip) leads the player away from the tutorial foxes,
// because equipping is refused in combat (controller 2026-12-25, option A):
// its marker lm_qh_yi_rest stands at 青丘驿, farther from the tutorial
// circle's centre than the fox's leash, so no tutorial fox follows there.
func TestW01TutorialRestMarkerBeyondLeash(t *testing.T) {
	m := solidMap(t, "w01")
	p, _ := tutorialPool(t, m)
	var leash int64
	for _, r := range repoSnapshot(t).Rows("monster/monster_templates") {
		if r["id"] == "m101_tut" {
			l, _ := r["leash_m"].(int64)
			leash = l * 1000
		}
	}
	if leash <= 0 {
		t.Fatal("m101_tut has no leash_m")
	}
	var mk *Marker
	for i := range m.Markers {
		if m.Markers[i].ID == "lm_qh_yi_rest" {
			mk = &m.Markers[i]
		}
	}
	if mk == nil || !mk.Enabled || mk.Type != "LANDMARK" {
		t.Fatalf("lm_qh_yi_rest missing, disabled or not a LANDMARK: %+v", mk)
	}
	if d := distMM(mk.Circle.C, p.circles[0].Circle.C); d <= float64(leash) {
		t.Errorf("lm_qh_yi_rest is %.0f mm from the tutorial circle, within the fox leash %d mm", d, leash)
	}
}
