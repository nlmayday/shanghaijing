package formal

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// w02 (黑水泽) normal bands, white-box SP-BS-A/B/C: M201/M202, M201/M203,
// M202/M203, each on its 18 fixed points <band circle>_01 … _18 of the w02 map.
var w02Pools = []poolWant{
	{"heishui_a_normal", "sp_bs_a", []string{"m201", "m202"}},
	{"heishui_b_normal", "sp_bs_b", []string{"m201", "m203"}},
	{"heishui_c_normal", "sp_bs_c", []string{"m202", "m203"}},
}

func TestW02NormalPools(t *testing.T) {
	pools := byKey(t, table(t, "world/spawn_groups"), "id")
	if _, old := pools["heishui_normal"]; old {
		t.Error("the P0 placeholder heishui_normal must be replaced by the three band pools")
	}
	for _, w := range w02Pools {
		p, ok := pools[w.id]
		if !ok {
			t.Fatalf("pool %s missing", w.id)
		}
		if str(p["pool_id"]) != w.id || str(p["map_id"]) != "w02" {
			t.Errorf("%s: pool_id %v map_id %v", w.id, p["pool_id"], p["map_id"])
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
		if str(p["respawn_window_ref"]) != "param:WORLD-SPAWN-GROUPS-V1/respawn.normal" || str(p["budget_id"]) != "SPAWN-NORMAL" {
			t.Errorf("%s: window %v budget %v", w.id, p["respawn_window_ref"], p["budget_id"])
		}
	}
}

func TestW02PoolReferences(t *testing.T) {
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	maps, err := mapsrc.Load(reg, filepath.Join(repoData, "maps"))
	if err != nil {
		t.Fatal(err)
	}
	w02, ok := maps.Map("w02")
	if !ok {
		t.Fatal("map w02 not loaded")
	}
	mrow := byKey(t, table(t, "world/maps"), "id")["w02"]
	var want []string
	for _, w := range w02Pools {
		want = append(want, w.id)
	}
	if got := strs(mrow["spawn_refs"]); !slices.Equal(got, want) {
		t.Errorf("w02 spawn_refs %v, want %v", got, want)
	}
	pools := byKey(t, table(t, "world/spawn_groups"), "id")
	monsters := monsterRows(t)
	for _, w := range w02Pools {
		p := pools[w.id]
		for _, id := range strs(p["points"]) {
			if k, ok := w02.Kind(id); !ok || k != "spawn_circles" {
				t.Errorf("%s: point %s kind %q found %v", w.id, id, k, ok)
			}
		}
		for _, m := range strs(p["monster_pool"]) {
			if _, ok := monsters[m]; !ok {
				t.Errorf("%s: monster %s missing", w.id, m)
			}
		}
	}
}
