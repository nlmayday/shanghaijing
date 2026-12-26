package mapbake

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// DEC-173 白盒：黑水泽 W02（03_content/10§3.2）与山海城 TOWN-01（§3.6）两张新图用正式距离规则烘焙，
// 录有白盒表的对象，出生、复活与出口两两可达（§7 第 9 条：每个区域出口可从本图安全营地步行到达）。

var mapsRoot = filepath.Join("..", "..", "..", "..", "data", "maps")

var bakedMaps sync.Map // map_id → *bakeOnce

type bakeOnce struct {
	once sync.Once
	raw  []byte // map.bake.json
	b    baked
	err  error
}

// bakeRepoMap bakes data/maps/<id>/map.yaml with the formal rules, once per
// test binary, and checks the bake is reproducible. Every test of a repo map
// shares this bake: a 220 m map with the walking-time rules takes tens of
// seconds under -race on a loaded machine.
func bakeRepoMap(t *testing.T, id string) baked {
	t.Helper()
	return repoBake(t, id).b
}

// bakeRepoMapJSON is bakeRepoMap's map.bake.json, for tests that read keys
// baked does not carry.
func bakeRepoMapJSON(t *testing.T, id string) []byte {
	t.Helper()
	return repoBake(t, id).raw
}

func repoBake(t *testing.T, id string) *bakeOnce {
	t.Helper()
	rules := formalRules(t)
	v, _ := bakedMaps.LoadOrStore(id, &bakeOnce{})
	o := v.(*bakeOnce)
	o.once.Do(func() {
		src, err := os.ReadFile(filepath.Join(mapsRoot, id, "map.yaml"))
		if err != nil {
			o.err = err
			return
		}
		res, err := Bake(src, rules)
		if err != nil {
			o.err = err
			return
		}
		again, err := Bake(src, rules)
		if err != nil || !bytes.Equal(res.Bake, again.Bake) {
			o.err = fmt.Errorf("%s does not bake reproducibly: %v", id, err)
			return
		}
		o.raw = res.Bake
		o.err = json.Unmarshal(res.Bake, &o.b)
	})
	if o.err != nil {
		t.Fatal(o.err)
	}
	return o
}

func TestW02AndTown01BakeWithDistanceRules(t *testing.T) {
	for _, c := range []struct {
		id      string
		size    int64
		navmesh int64
	}{{"w02", 220_000, 2}, {"town01", 160_000, 3}} {
		b := bakeRepoMap(t, c.id)
		if b.MapID != c.id || b.Navmesh != c.navmesh {
			t.Errorf("%s: map_id %q navmesh %d, want %d", c.id, b.MapID, b.Navmesh, c.navmesh)
		}
		if b.SizeMM.X != c.size || b.SizeMM.Y != c.size {
			t.Errorf("%s: size %+v, want %d mm square", c.id, b.SizeMM, c.size)
		}
		t.Logf("%s content_hash %s", c.id, b.ContentHash)
	}
}

func hasIDs(t *testing.T, mapID string, b baked, ids ...string) {
	t.Helper()
	seen := map[string]bool{}
	for _, x := range b.Blockers {
		seen[x.ID] = true
	}
	for _, x := range b.SafeZones {
		seen[x.ID] = true
	}
	for _, x := range b.Routes {
		seen[x.ID] = true
	}
	for _, list := range [][]bakedCircle{b.SpawnPoints, b.RespawnPoints, b.SpawnCircles, b.Markers} {
		for _, x := range list {
			seen[x.ID] = true
		}
	}
	for _, id := range ids {
		if !seen[id] {
			t.Errorf("%s: object %s missing", mapID, id)
		}
	}
}

// 白盒表 §3.2 的对象（ID 转小写下划线）。
func TestW02HasTheWhiteBoxObjects(t *testing.T) {
	b := bakeRepoMap(t, "w02")
	hasIDs(t, "w02", b, "safe_bs", "spawn_bs", "respawn_bs", "blk_bs_1", "blk_bs_2", "blk_bs_3", "blk_bs_4",
		"loop_bs_dry", "loop_bs_heart", "path_bs_wreck", "rare_bs_m206", "sp_bs_a", "sp_bs_b", "sp_bs_c",
		"el_bs_1", "el_bs_2", "boss_bs", "cave_bs_chenze", "cave_bs_xuanshe", "gate_bs_qh", "gate_bs_city",
		"ex_bs_1", "ex_bs_2", "ex_bs_3", "dj_bs", "lm_bs_chenzhou", "lm_bs_xuanshebei", "lm_bs_kuhetan",
		"lm_bs_egutan", "lm_bs_zexin", "lm_bs_waystone", "vp_bs", "np_bs_1", "np_bs_2",
		"npc_bs_01_stand", "npc_bs_02_stand", "npc_bs_04_stand", "npc_bs_05_stand")
	bands := map[string]int{}
	for _, c := range b.SpawnCircles {
		if c.R == 1000 && len(c.ID) > 8 {
			bands[c.ID[:7]]++
		}
	}
	for _, band := range []string{"sp_bs_a", "sp_bs_b", "sp_bs_c"} {
		if bands[band] != 18 { // 03_content/10§5.1 点位数 18
			t.Errorf("%s has %d fixed points, want 18", band, bands[band])
		}
	}
}

// 白盒表 §3.6：全图安全区、三座城门、十二名服务 NPC 站位（带朝向）、十处功能点。
func TestTown01HasTheWhiteBoxObjects(t *testing.T) {
	b := bakeRepoMap(t, "town01")
	hasIDs(t, "town01", b, "safe_sh", "town_pad", "town_arr_qh", "town_arr_bs", "respawn_sh",
		"blk_sh_1", "blk_sh_2", "blk_sh_3", "blk_sh_4", "blk_sh_5", "blk_sh_6",
		"gate_sh_qh", "gate_sh_bs", "gate_sh_cy", "lm_sh_kunlun_gate", "st_sh_southwest", "st_sh_ring")
	npcs := 0
	for _, m := range b.Markers {
		if m.Type == "NPC" {
			npcs++
		}
	}
	if npcs != 12 {
		t.Errorf("town01 has %d NPC stand markers, want 12 (NPC-SH-01…12)", npcs)
	}
	if len(b.SpawnCircles) != 0 {
		t.Errorf("town01 has %d spawn circles; the city spawns no monsters", len(b.SpawnCircles))
	}
}

// §7 第 9 条与 DEC-2026-111②：出生点、复活点与每个启用的出口两两可达。
func TestNewMapsPointsAndGatesReachable(t *testing.T) {
	for _, id := range []string{"w02", "town01"} {
		b := bakeRepoMap(t, id)
		g := newWalkGrid(b)
		pts := append(append([]bakedCircle(nil), b.SpawnPoints...), b.RespawnPoints...)
		for _, m := range b.Markers {
			if m.Type == "GATE" && m.Enabled {
				pts = append(pts, m)
			}
		}
		from := b.SpawnPoints[0]
		d := g.distances(from.X, from.Y)
		for _, p := range pts {
			if g.at(d, p.X, p.Y) == math.MaxInt64 {
				t.Errorf("%s: %s cannot be reached from %s", id, p.ID, from.ID)
			}
		}
	}
}
