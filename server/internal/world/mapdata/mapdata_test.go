package mapdata_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// P1-A02: loading the bake product, standable and blocked judgements in
// integer millimetres (data/maps/README.md §4.5), safe zones, scene type
// from configuration, and hash checks.

func TestSampleStandableInsideAndBeside(t *testing.T) {
	m := sample(t)
	cases := []struct {
		name string
		p    mapdata.Point
		want bool
	}{
		{"inside blk_wall", mapdata.Point{X: 10000, Y: 7000}, false},
		{"on blk_wall edge", mapdata.Point{X: 8000, Y: 7000}, false},
		{"0.25 m west of blk_wall", mapdata.Point{X: 7750, Y: 7000}, true},
		{"inside blk_rock", mapdata.Point{X: 15000, Y: 13000}, false},
		{"0.25 m beyond the hypotenuse", mapdata.Point{X: 16177, Y: 14177}, true},
		{"open ground", mapdata.Point{X: 3000, Y: 15000}, true},
		{"map corner", mapdata.Point{X: 0, Y: 0}, true},
		{"outside the map", mapdata.Point{X: -1, Y: 5000}, false},
		{"beyond the north edge", mapdata.Point{X: 5000, Y: 20001}, false},
	}
	for _, c := range cases {
		if got := m.Standable(c.p); got != c.want {
			t.Errorf("%s %v: standable %v, want %v", c.name, c.p, got, c.want)
		}
	}
}

// The probes of the sample map are the judgement contract the baker (D02)
// and the client (C06) already agree on; the server matches each one.
func TestSampleProbesMatch(t *testing.T) {
	m := sample(t)
	p := parseProbes(t, readFile(t, filepath.Join(sampleDir, "expected.probes.json")))
	if len(p.Points) != 254 || len(p.Segments) != 7 {
		t.Fatalf("probe file has %d points, %d segments; want 254, 7", len(p.Points), len(p.Segments))
	}
	assertProbes(t, m, p)
}

// w01 is baked by the D-line baker in-process; its probes (every blocker
// edge of a 220 m map) must agree point for point with mapdata.
func TestW01ProbesMatchBaker(t *testing.T) {
	m := w01(t)
	p := parseProbes(t, bakedW01(t).Probes)
	if len(p.Points) == 0 {
		t.Fatal("w01 has no probe points")
	}
	assertProbes(t, m, p)
}

func assertProbes(t *testing.T, m *mapdata.Map, p probes) {
	t.Helper()
	for _, q := range p.Points {
		if got := m.Standable(mapdata.Point{X: q.X, Y: q.Y}); got != q.Standable {
			t.Errorf("probe %s edge %d k %d %s (%d, %d): standable %v, want %v",
				q.Blocker, q.Edge, q.K, q.Side, q.X, q.Y, got, q.Standable)
		}
	}
	for _, s := range p.Segments {
		if got := m.SegmentBlocked(pt(s.A), pt(s.B)); got != s.Blocked {
			t.Errorf("segment %s: blocked %v, want %v", s.Name, got, s.Blocked)
		}
	}
}

func TestSegmentBlockedFourCases(t *testing.T) {
	m := sample(t)
	cases := []struct {
		name string
		a, b mapdata.Point
		want bool
	}{
		{"crosses blk_wall", mapdata.Point{X: 6000, Y: 7000}, mapdata.Point{X: 14000, Y: 7000}, true},
		{"grazes the corner (8,4)", mapdata.Point{X: 7000, Y: 5000}, mapdata.Point{X: 9000, Y: 3000}, true},
		{"runs along the west edge", mapdata.Point{X: 8000, Y: 3000}, mapdata.Point{X: 8000, Y: 11000}, true},
		{"ends on the west edge", mapdata.Point{X: 6000, Y: 7000}, mapdata.Point{X: 8000, Y: 7000}, true},
		{"parallel 0.5 m off the edge", mapdata.Point{X: 7500, Y: 3000}, mapdata.Point{X: 7500, Y: 11000}, false},
		{"misses the corner by 1 mm", mapdata.Point{X: 7000, Y: 4999}, mapdata.Point{X: 7999, Y: 4000}, false},
		{"leaves the map", mapdata.Point{X: 1000, Y: 1000}, mapdata.Point{X: -1, Y: 1000}, true},
		{"zero length on open ground", mapdata.Point{X: 3000, Y: 3000}, mapdata.Point{X: 3000, Y: 3000}, false},
	}
	for _, c := range cases {
		if got := m.SegmentBlocked(c.a, c.b); got != c.want {
			t.Errorf("%s: blocked %v, want %v", c.name, got, c.want)
		}
		if got := m.SegmentBlocked(c.b, c.a); got != c.want {
			t.Errorf("%s reversed: blocked %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSafeZones(t *testing.T) {
	m := sample(t)
	cases := []struct {
		name string
		p    mapdata.Point
		id   string
	}{
		{"circle centre", mapdata.Point{X: 17000, Y: 4000}, "safe_shrine"},
		{"circle rim", mapdata.Point{X: 19000, Y: 4000}, "safe_shrine"},
		{"just outside the circle", mapdata.Point{X: 17000, Y: 6001}, ""},
		{"inside the polygon", mapdata.Point{X: 3000, Y: 3000}, "safe_camp"},
		{"outside the polygon", mapdata.Point{X: 6001, Y: 3000}, ""},
		{"on the polygon edge", mapdata.Point{X: 6000, Y: 3000}, "safe_camp"},
		{"on the polygon vertex", mapdata.Point{X: 6000, Y: 6000}, "safe_camp"},
		{"on the south edge", mapdata.Point{X: 3000, Y: 1000}, "safe_camp"},
		{"1 mm outside the south edge", mapdata.Point{X: 3000, Y: 999}, ""},
	}
	for _, c := range cases {
		z, ok := m.SafeZoneAt(c.p)
		if (c.id != "") != ok || (ok && z.ID != c.id) {
			t.Errorf("%s %v: safe zone (%q, %v), want %q", c.name, c.p, z.ID, ok, c.id)
		}
		if got := m.InSafeZone(c.p); got != (c.id != "") {
			t.Errorf("%s: InSafeZone %v", c.name, got)
		}
	}
	z, ok := m.SafeZone("safe_camp")
	if !ok || z.ProjectileRule != "VOID_ON_ENTER" || z.NoticeKey != "loc.world.safe_zone.camp" {
		t.Errorf("SafeZone(safe_camp) = %+v, %v", z, ok)
	}
}

func TestPointQueries(t *testing.T) {
	m := sample(t)
	if m.ID() != "test_s05_square" || m.SceneType() != "FIELD" || m.NavmeshVersion() != 1 {
		t.Errorf("identity %s %s %d", m.ID(), m.SceneType(), m.NavmeshVersion())
	}
	if s := m.Size(); s != (mapdata.Point{X: 20000, Y: 20000}) {
		t.Errorf("size %v", s)
	}
	sp := m.SpawnPoints()
	if len(sp) != 1 || sp[0].ID != "spawn_main" || sp[0].Center != (mapdata.Point{X: 3500, Y: 3500}) ||
		sp[0].RadiusMM != 1000 || sp[0].RotationDeg != 45 {
		t.Errorf("spawn points %+v", sp)
	}
	if rp, ok := m.RespawnPoint("respawn_camp"); !ok || rp.Center != (mapdata.Point{X: 4000, Y: 2000}) || rp.RotationDeg != 90 {
		t.Errorf("respawn point %+v %v", rp, ok)
	}
	if len(m.RespawnPoints()) != 1 {
		t.Errorf("respawn points %+v", m.RespawnPoints())
	}
	if c, ok := m.SpawnCircle("pool_a"); !ok || c.Center != (mapdata.Point{X: 4000, Y: 15000}) || c.RadiusMM != 2500 || !c.Enabled {
		t.Errorf("spawn circle %+v %v", c, ok)
	}
	if _, ok := m.SpawnCircle("respawn_camp"); ok {
		t.Error("a respawn point answered as a spawn circle")
	}
	if mk, ok := m.Marker("elite_e"); !ok || mk.Enabled || mk.Type != "ELITE" {
		t.Errorf("marker %+v %v", mk, ok)
	}
}

func TestSceneTypeFromConfig(t *testing.T) {
	for _, st := range []string{"SAFE", "FIELD", "CAVE_HUANG", "TOURNAMENT"} {
		s, err := mapdata.SceneOf(fakeMapConfig("m1", st, 3), "m1")
		if err != nil || s.SceneType != st || s.NavmeshVersion != 3 || s.MapID != "m1" {
			t.Errorf("%s: scene %+v, %v", st, s, err)
		}
	}
	if _, err := mapdata.SceneOf(fakeMapConfig("m1", "", 1), "m1"); !errors.Is(err, mapdata.ErrNoSceneType) {
		t.Errorf("unmarked scene type: err %v, want ErrNoSceneType", err)
	}
	if _, err := mapdata.SceneOf(fakeMapConfig("m1", "MOON", 1), "m1"); !errors.Is(err, mapdata.ErrNoSceneType) {
		t.Errorf("scene type not in pk/scene_rules: err %v, want ErrNoSceneType", err)
	}
	if _, err := mapdata.SceneOf(fakeMapConfig("m1", "FIELD", 1), "m2"); !errors.Is(err, mapdata.ErrNotConfigured) {
		t.Errorf("map without a world/maps row: err %v, want ErrNotConfigured", err)
	}
	// The formal configuration marks w01 as a field map.
	s, err := mapdata.SceneOf(repoSnapshot(t), "w01")
	if err != nil || s.SceneType != "FIELD" {
		t.Errorf("w01 scene %+v, %v", s, err)
	}
	if got := w01(t).SceneType(); got != "FIELD" {
		t.Errorf("loaded w01 scene type %q", got)
	}
}

func TestLoadRejectsUnmarkedScene(t *testing.T) {
	bake := readFile(t, filepath.Join(sampleDir, "expected.bake.json"))
	if _, err := mapdata.Load(bake, mapdata.Options{Scene: mapdata.Scene{MapID: "test_s05_square", NavmeshVersion: 1}}); !errors.Is(err, mapdata.ErrNoSceneType) {
		t.Errorf("load without a scene type: err %v, want ErrNoSceneType", err)
	}
}

func TestLoadRejectsHashMismatch(t *testing.T) {
	bake := readFile(t, filepath.Join(sampleDir, "expected.bake.json"))
	src := readFile(t, filepath.Join(sampleDir, "map.yaml"))
	scene := mapdata.Scene{MapID: "test_s05_square", SceneType: "FIELD", NavmeshVersion: 1}

	// A grid edited after baking: content_hash no longer matches.
	tampered := bytes.Replace(bake, []byte(`"........................................"`), []byte(`"#......................................."`), 1)
	if bytes.Equal(tampered, bake) {
		t.Fatal("fixture: no all-walkable row to tamper with")
	}
	m, err := mapdata.Load(tampered, mapdata.Options{Scene: scene, Source: src})
	if !errors.Is(err, mapdata.ErrContentHash) || m != nil {
		t.Errorf("tampered grid: map %v, err %v; want nil, ErrContentHash", m, err)
	}

	// The source changed since the bake: source_hash is stale.
	edited := bytes.Replace(src, []byte("[[8, 4], [12, 4], [12, 10], [8, 10]]"), []byte("[[8, 4], [12.5, 4], [12, 10], [8, 10]]"), 1)
	if bytes.Equal(edited, src) {
		t.Fatal("fixture: blk_wall polygon not found in map.yaml")
	}
	m, err = mapdata.Load(bake, mapdata.Options{Scene: scene, Source: edited})
	if !errors.Is(err, mapdata.ErrSourceHash) || m != nil {
		t.Errorf("stale bake: map %v, err %v; want nil, ErrSourceHash", m, err)
	}

	// The configuration expects another navmesh version or another map.
	if _, err := mapdata.Load(bake, mapdata.Options{Scene: mapdata.Scene{MapID: "test_s05_square", SceneType: "FIELD", NavmeshVersion: 2}}); !errors.Is(err, mapdata.ErrNavmeshVersion) {
		t.Errorf("navmesh version mismatch: err %v", err)
	}
	if _, err := mapdata.Load(bake, mapdata.Options{Scene: mapdata.Scene{MapID: "w01", SceneType: "FIELD", NavmeshVersion: 1}}); err == nil {
		t.Error("map id mismatch accepted")
	}
	if _, err := mapdata.Load([]byte("{"), mapdata.Options{Scene: scene}); err == nil {
		t.Error("broken JSON accepted")
	}
}

func TestW01Objects(t *testing.T) {
	m := w01(t)
	if m.Size() != (mapdata.Point{X: 220000, Y: 220000}) {
		t.Errorf("w01 size %v", m.Size())
	}
	for _, sp := range append(m.SpawnPoints(), m.RespawnPoints()...) {
		if !m.Standable(sp.Center) {
			t.Errorf("%s at %v is not standable", sp.ID, sp.Center)
		}
	}
	if len(m.SpawnPoints()) == 0 || len(m.RespawnPoints()) == 0 || len(m.SafeZones()) == 0 || len(m.SpawnCircles()) == 0 {
		t.Errorf("w01 lacks objects: %d spawn, %d respawn, %d safe, %d pools",
			len(m.SpawnPoints()), len(m.RespawnPoints()), len(m.SafeZones()), len(m.SpawnCircles()))
	}
}
