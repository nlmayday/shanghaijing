package mapbake

import (
	"strings"
	"testing"
)

// ISS-371c (总指挥 2026-12-28, option 1): a spawn band circle — a spawn
// circle some other spawn circle extends with _<number> — is only drawn on
// the minimap; the monsters spawn at its fixed points. The footprint, camp
// gap and prop rules therefore measure the points, not the band circle.

func bandMap() *Map {
	return &Map{
		SafeZones: []SafeZone{{ID: "safe", Shape: Shape{Circle: &Circle{C: Pt{X: 50_000, Y: 50_000}, R: 10_000}}}},
		SpawnCircles: []SpawnCircle{
			// The band edge is 10 m from the camp edge, its point's edge 25 m.
			{ID: "band", Circle: Circle{C: Pt{X: 50_000, Y: 90_000}, R: 20_000}, Enabled: true},
			{ID: "band_01", Circle: Circle{C: Pt{X: 50_000, Y: 86_000}, R: 1000}, Enabled: true},
			{ID: "lone", Circle: Circle{C: Pt{X: 150_000, Y: 150_000}, R: 3000}, Enabled: true},
		},
	}
}

func TestBandCirclesMarked(t *testing.T) {
	m := bandMap()
	markBands(m)
	want := map[string]bool{"band": true, "band_01": false, "lone": false}
	for _, s := range m.SpawnCircles {
		if s.Band != want[s.ID] {
			t.Errorf("%s band = %v, want %v", s.ID, s.Band, want[s.ID])
		}
	}
}

func TestParseMarksBands(t *testing.T) {
	m, err := Parse([]byte(bandSource))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range m.SpawnCircles {
		if s.Band != (s.ID == "band") {
			t.Errorf("%s band = %v", s.ID, s.Band)
		}
	}
}

var bandSource = strings.Replace(baseMap, "spawn_circles:\n", "spawn_circles:\n"+
	"  - {id: band, x_m: 40, y_m: 40, radius_m: 6}\n"+
	"  - {id: band_01, x_m: 41, y_m: 41, radius_m: 1}\n", 1)

func TestSpawnSafeGapIgnoresBandCircle(t *testing.T) {
	m := bandMap()
	markBands(m)
	c := &checker{m: m}
	c.spawnSafeGap(18_000, 3000)
	if len(c.issues) != 0 {
		t.Fatalf("band circle measured for the camp gap: %v", c.issues)
	}
	m.SpawnCircles[1].Circle.C.Y = 75_000 // point edge 14 m from the camp edge
	c = &checker{m: m}
	c.spawnSafeGap(18_000, 3000)
	if len(c.issues) != 1 || c.issues[0].Object != "band_01" {
		t.Fatalf("band point too near the camp accepted: %v", c.issues)
	}
}

func TestFootprintIgnoresBandCircle(t *testing.T) {
	m := bandMap()
	m.SafeZones = nil
	m.Markers = []Marker{{ID: "lm", Type: "LANDMARK", Circle: Circle{C: Pt{X: 50_000, Y: 100_000}, R: 4000}, Enabled: true}}
	markBands(m)
	c := &checker{m: m}
	c.footprints()
	if len(c.issues) != 0 {
		t.Fatalf("band circle treated as play space: %v", c.issues)
	}
	m.Markers[0].Circle.C.Y = 89_000 // 3 m from band_01: overlaps the point
	c = &checker{m: m}
	c.footprints()
	if len(c.issues) != 1 || !footprintIssue(c.issues, "lm", "band_01") {
		t.Fatalf("footprint on a band point accepted: %v", c.issues)
	}
}
