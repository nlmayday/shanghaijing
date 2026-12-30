package main

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
)

// P2-D05: after a full bake the tool checks that the region exits of
// world/portals pair up (03_content/10§2.1, §7 item 9). Portals leaving a map
// that is not in the maps directory are skipped (fixture directories hold
// only sample maps); a portal into a missing map is reported.
func TestGatePairIssuesSkipForeignMaps(t *testing.T) {
	src := []byte(`map_id: a
format_version: 1
navmesh_version: 1
sources: [x]
size_m: {x_m: 30, y_m: 30}
blockers: []
safe_zones: []
spawn_points:
  - {id: spawn_main, x_m: 3, y_m: 3, radius_m: 1, rotation_deg: 0}
respawn_points: []
spawn_circles: []
routes: []
markers:
  - {id: gate_a, marker_type: GATE, x_m: 20, y_m: 20, radius_m: 2}
`)
	m, err := mapbake.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	maps := map[string]*mapbake.Map{"a": m}
	foreign := []mapbake.Portal{{ID: "p_xy", MapID: "x", GateMarkerID: "g", DestMapID: "y"}}
	if is := gatePairIssues(maps, foreign); len(is) != 0 {
		t.Fatalf("foreign portal checked: %v", is)
	}
	oneWay := append(foreign, mapbake.Portal{ID: "p_ab", MapID: "a", GateMarkerID: "gate_a", DestMapID: "b"})
	is := gatePairIssues(maps, oneWay)
	if len(is) == 0 || is[0].Object != "p_ab" || is[0].Check != mapbake.CheckGatePair {
		t.Fatalf("one-way portal into a missing map not reported: %v", is)
	}
}
