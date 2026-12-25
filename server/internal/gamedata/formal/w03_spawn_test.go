package formal

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// w03 (赤炎山) normal bands, white-box SP-CY-A/B/C (03_content/10§3.3): M301/M302,
// M302/M303, M301/M303, each on its 18 fixed points <band circle>_01 … _18 of the
// w03 map (总指挥 2026-12-25 审过 W03 v1, Q11). The pools run since m301–m303
// got their skills and placeholder sprites (总指挥 2026-12-25, P3-D05 monsters).
var w03Pools = []poolWant{
	{"chiyan_a_normal", "sp_cy_a", []string{"m301", "m302"}},
	{"chiyan_b_normal", "sp_cy_b", []string{"m302", "m303"}},
	{"chiyan_c_normal", "sp_cy_c", []string{"m301", "m303"}},
}

func TestW03NormalPoolsPerBand(t *testing.T) {
	pools := byKey(t, table(t, "world/spawn_groups"), "id")
	if _, old := pools["chiyan_shan_normal"]; old {
		t.Error("the P0 placeholder chiyan_shan_normal must be replaced by the three band pools")
	}
	for _, w := range w03Pools {
		p, ok := pools[w.id]
		if !ok {
			t.Fatalf("pool %s missing", w.id)
		}
		if str(p["pool_id"]) != w.id || str(p["map_id"]) != "w03" {
			t.Errorf("%s: pool_id %v map_id %v", w.id, p["pool_id"], p["map_id"])
		}
		if st := str(p["status"]); st != "" && st != "active" {
			t.Errorf("%s: status %v, want active", w.id, p["status"])
		}
		if str(p["respawn_window_ref"]) != "param:WORLD-SPAWN-GROUPS-V1/respawn.normal" || str(p["budget_id"]) != "SPAWN-NORMAL" {
			t.Errorf("%s: window %v budget %v", w.id, p["respawn_window_ref"], p["budget_id"])
		}
		if got := strs(p["monster_pool"]); !slices.Equal(got, w.monsters) {
			t.Errorf("%s: monster_pool %v, want %v", w.id, got, w.monsters)
		}
		want := make([]string, 0, 18)
		for k := 1; k <= 18; k++ {
			want = append(want, fmt.Sprintf("%s_%02d", w.point, k))
		}
		if got := strs(p["points"]); !slices.Equal(got, want) {
			t.Errorf("%s: points %v, want %v", w.id, got, want)
		}
		if p["one_per_point"] != true || p["alive_limit"] == nil || ival(t, p["alive_limit"]) != 12 ||
			p["return_radius_m"] == nil || ival(t, p["return_radius_m"]) != 20 {
			t.Errorf("%s: one_per_point %v alive_limit %v return_radius_m %v", w.id, p["one_per_point"], p["alive_limit"], p["return_radius_m"])
		}
	}
}

func TestW03PoolPointsOnTheMap(t *testing.T) {
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	maps, err := mapsrc.Load(reg, filepath.Join(repoData, "maps"))
	if err != nil {
		t.Fatal(err)
	}
	w03, ok := maps.Map("w03")
	if !ok {
		t.Fatal("map w03 not loaded")
	}
	pools := byKey(t, table(t, "world/spawn_groups"), "id")
	for _, w := range w03Pools {
		for _, id := range strs(pools[w.id]["points"]) {
			if k, ok := w03.Kind(id); !ok || k != "spawn_circles" {
				t.Errorf("%s: point %s kind %q found %v", w.id, id, k, ok)
			}
		}
	}
}
