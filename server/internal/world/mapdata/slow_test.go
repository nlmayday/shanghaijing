package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// slowSource is a 20 m map with a polygon and a circle slow zone and a GATE
// marker (P2-A14: 黑水泽深泽区 shapes come from the map source's slow_zones).
const slowSource = `map_id: test_slow
format_version: 1
navmesh_version: 1
sources: [docs/tasks/P2/A.md P2-A14]
size_m: {x_m: 20, y_m: 20}
blockers: []
safe_zones: []
slow_zones:
  - {id: dz_a, hazard_id: hz_marsh, polygon: [[2, 2], [8, 2], [8, 8], [2, 8]]}
  - {id: dz_b, hazard_id: hz_marsh, circle: {x_m: 15, y_m: 15, radius_m: 2}}
spawn_points:
  - {id: sp_main, x_m: 10, y_m: 10, radius_m: 1, rotation_deg: 0}
respawn_points: []
spawn_circles: []
routes: []
markers:
  - {id: gate_a, marker_type: GATE, x_m: 18, y_m: 2, radius_m: 1.5}
  - {id: npc_a, marker_type: NPC, x_m: 5, y_m: 15, radius_m: 1, facing_deg: 315}
`

func loadSlow(t *testing.T) *mapdata.Map {
	t.Helper()
	res, err := mapbake.Bake([]byte(slowSource), mapbake.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	sc, err := mapdata.SceneOf(fakeMapConfig("test_slow", "FIELD", 1), "test_slow")
	if err != nil {
		t.Fatal(err)
	}
	m, err := mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: []byte(slowSource)})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The bake carries slow_zones and the loaded map answers which slow zone
// (and so which hazard) a point is in, boundary included; outside none.
func TestSlowZoneAt(t *testing.T) {
	m := loadSlow(t)
	for _, tc := range []struct {
		at     geom.Pt
		zone   string
		hazard string
	}{
		{geom.Pt{X: 5_000, Y: 5_000}, "dz_a", "hz_marsh"},
		{geom.Pt{X: 8_000, Y: 5_000}, "dz_a", "hz_marsh"}, // on the edge
		{geom.Pt{X: 15_000, Y: 16_500}, "dz_b", "hz_marsh"},
		{geom.Pt{X: 10_000, Y: 10_000}, "", ""},
	} {
		z, ok := m.SlowZoneAt(tc.at)
		if ok != (tc.zone != "") || z.ID != tc.zone || z.HazardID != tc.hazard {
			t.Fatalf("%v: got %+v %v, want %s/%s", tc.at, z, ok, tc.zone, tc.hazard)
		}
	}
	if got := len(m.SlowZones()); got != 2 {
		t.Fatalf("%d slow zones, want 2", got)
	}
}

// GATE markers load with their circle (region exits read them, P2-A14).
func TestGateMarkerLoads(t *testing.T) {
	m := loadSlow(t)
	g, ok := m.Marker("gate_a")
	if !ok || g.Type != "GATE" || g.Center != (geom.Pt{X: 18_000, Y: 2_000}) || g.RadiusMM != 1_500 {
		t.Fatalf("gate_a: %+v %v", g, ok)
	}
}

// 地图标记的可选朝向 facing_deg（0 为东、逆时针，DEC-173 w01 v3）加载为毫度；没写的为 0（朝东）。
func TestMarkerFacingLoads(t *testing.T) {
	m := loadSlow(t)
	if mk, ok := m.Marker("npc_a"); !ok || mk.FacingMdeg != 315_000 {
		t.Fatalf("npc_a: %+v %v, want facing 315000", mk, ok)
	}
	if g, _ := m.Marker("gate_a"); g.FacingMdeg != 0 {
		t.Fatalf("gate_a facing %d, want 0", g.FacingMdeg)
	}
}
