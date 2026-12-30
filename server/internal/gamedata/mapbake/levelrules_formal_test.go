package mapbake

import (
	"os"
	"path/filepath"
	"testing"
)

// P2-D05 on the formal data: the three P2 maps bake with the level-design
// checks on (repoBake fails on any issue), the region exits pair up across
// the maps of world/portals, and cave entrances, extraction points and
// tribulation platforms are recorded but not enabled.

var p2Maps = []string{"w01", "w02", "town01"}

func parseRepoMap(t *testing.T, id string) *Map {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(mapsRoot, id, "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return mustParse(t, string(src))
}

func TestP2D05MapsPassLevelRules(t *testing.T) {
	r := formalRules(t)
	if r.GateSpawnGapMM <= 0 || r.EliteSafeGapMM <= 0 || r.EliteSpacingMM <= 0 || r.NPCSpacingMM <= 0 {
		t.Fatalf("P2-D05 distances missing from %s: %+v", RulesParamSet, r)
	}
	for _, id := range p2Maps {
		bakeRepoMap(t, id) // fails the test on any check issue
	}
}

func TestP2D05GatePairsOnFormalData(t *testing.T) {
	portals := PortalsFromRows(repoSnapshot(t).ActiveRows(PortalTable))
	if len(portals) == 0 {
		t.Fatal("world/portals has no rows")
	}
	maps := map[string]*Map{}
	for _, p := range portals {
		for _, id := range []string{p.MapID, p.DestMapID} {
			if _, ok := maps[id]; !ok {
				maps[id] = parseRepoMap(t, id)
			}
		}
	}
	if is := CheckGatePairs(maps, portals); len(is) != 0 {
		t.Fatalf("gate pairs: %v", is)
	}
}

// 03_content/10§3.1, §3.2: w01 records one cave entrance (the second is
// reached through the exit to w02), three extraction points and one
// tribulation platform; w02 two cave entrances, three extraction points and
// one platform; the city has none.
func TestP2D05StageInactiveOnFormalData(t *testing.T) {
	want := map[string]map[string]int{
		"w01":    {"CAVE_ENTRANCE": 1, ExtractionMarker: 3, "TRIBULATION": 1},
		"w02":    {"CAVE_ENTRANCE": 2, ExtractionMarker: 3, "TRIBULATION": 1},
		"town01": {},
	}
	for _, id := range p2Maps {
		m := parseRepoMap(t, id)
		if is := CheckStageInactive(m, StageInactiveMarkers); len(is) != 0 {
			t.Errorf("%s: %v", id, is)
		}
		got := map[string]int{}
		for _, mk := range m.Markers {
			for _, typ := range StageInactiveMarkers {
				if mk.Type == typ {
					got[typ]++
				}
			}
		}
		for _, typ := range StageInactiveMarkers {
			if got[typ] != want[id][typ] {
				t.Errorf("%s: %d %s markers, want %d", id, got[typ], typ, want[id][typ])
			}
		}
	}
}
