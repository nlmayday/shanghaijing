package world

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// DEC-173 白盒：青丘外围 w01、黑水泽 w02、山海城 town01 三张图按仓库配置一起装配。区域出口成对互通
// （03_content/10§2.1），程鹤的区域传送通山海城与黑水泽（24§4、§6；P2/D.md 他方请求 2026-12-16）。

var regionMaps struct {
	once sync.Once
	maps map[string]*mapdata.Map
	err  error
}

// formalRegionMaps bakes w02, w03 and town01 from the repository sources (w01
// comes from formalWorld).
func formalRegionMaps(tb testing.TB) map[string]*mapdata.Map {
	tb.Helper()
	snap, w01 := formalWorld(tb)
	regionMaps.once.Do(func() {
		regionMaps.maps = map[string]*mapdata.Map{"w01": w01}
		for _, id := range []string{"w02", "w03", "town01"} {
			src, err := os.ReadFile(filepath.Join("..", "..", "..", "data", "maps", id, "map.yaml"))
			if err != nil {
				regionMaps.err = err
				return
			}
			res, err := mapbake.Bake(src, mapbake.Rules{})
			if err != nil {
				regionMaps.err = err
				return
			}
			sc, err := mapdata.SceneOf(snap, id)
			if err != nil {
				regionMaps.err = err
				return
			}
			if regionMaps.maps[id], err = mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: src}); err != nil {
				regionMaps.err = err
				return
			}
		}
	})
	if regionMaps.err != nil {
		tb.Fatal(regionMaps.err)
	}
	return regionMaps.maps
}

func regionRuntime(tb testing.TB) (*Runtime, map[string]*mapdata.Map) {
	tb.Helper()
	snap, _ := formalWorld(tb)
	maps := formalRegionMaps(tb)
	var in []MapInput
	for _, id := range []string{"w01", "w02", "w03", "town01"} {
		in = append(in, MapInput{Map: maps[id], ContentHash: id + "-hash"})
	}
	r, err := Assemble(snap, Options{Maps: in})
	if err != nil {
		tb.Fatal(err)
	}
	return r, maps
}

// 山海城全图安全区（§3.6）：出生、复活与传送落点都在安全区内。
func TestTown01PointsInsideTheSafeZone(t *testing.T) {
	maps := formalRegionMaps(t)
	city := maps["town01"]
	if city.SceneType() != "SAFE" {
		t.Errorf("town01 scene_type %q, want SAFE", city.SceneType())
	}
	pts := append(city.SpawnPoints(), city.RespawnPoints()...)
	if len(pts) == 0 {
		t.Fatal("town01 has no spawn point")
	}
	for _, p := range pts {
		if !city.InSafeZone(p.Center) || !city.Standable(p.Center) {
			t.Errorf("town01 point %s at %v: safe %v standable %v", p.ID, p.Center, city.InSafeZone(p.Center), city.Standable(p.Center))
		}
	}
	w02 := maps["w02"]
	if sp, ok := w02.SpawnPoint("spawn_bs"); !ok || !w02.InSafeZone(sp.Center) {
		t.Errorf("w02 camp spawn spawn_bs %v not in the camp safe zone", sp.Center)
	}
}

// §2.1：出口成对连接，每个出口的目的地图在本进程运行、落点是目的地图上可站立的出生点；
// 落点在安全区内的三对（山海城一侧、泽畔寨一侧、青丘驿一侧）落在安全区里。
func TestRegionExitsConnectThePairs(t *testing.T) {
	r, maps := regionRuntime(t)
	want := map[port.MapID][]port.MapID{"w01": {"town01", "w02"}, "w02": {"town01", "w01"}, "w03": {"town01"}, "town01": {"w01", "w02", "w03"}}
	for from, dests := range want {
		var got []port.MapID
		for _, x := range r.exits[from] {
			got = append(got, x.Destination)
			dst := maps[string(x.Destination)]
			if dst == nil {
				t.Errorf("exit %s on %s leads to %s, not run", x.ID, from, x.Destination)
				continue
			}
			if x.Arrival == (mapdata.Point{}) || !dst.Standable(x.Arrival) {
				t.Errorf("exit %s on %s lands at %v on %s: not a standable arrival", x.ID, from, x.Arrival, x.Destination)
			}
			// 青丘—黑水两端是野外落点（§2.1），其余落点在安全区内。
			wild := (from == "w01" && x.Destination == "w02") || (from == "w02" && x.Destination == "w01")
			if !wild && !dst.InSafeZone(x.Arrival) {
				t.Errorf("exit %s on %s lands at %v outside %s's safe zones", x.ID, from, x.Arrival, x.Destination)
			}
		}
		sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
		sort.Slice(dests, func(i, j int) bool { return dests[i] < dests[j] })
		if !slices.Equal(got, dests) {
			t.Errorf("exits of %s lead to %v, want %v", from, got, dests)
		}
	}
}

// 总指挥 2026-12-16：w01 两个区域出口启用；从黑水泽走出口回青丘，落在东侧水道口 gate_qh_bs 旁边
// （§2.1“在对端出口落地”）：离出口圈心 15 米内、在出口圈外、可站立。
func TestW01GatesOpenAndMarshExitLandsByTheGate(t *testing.T) {
	r, maps := regionRuntime(t)
	w01 := maps["w01"]
	for _, id := range []string{"gate_qh_city", "gate_qh_bs"} {
		if m, ok := w01.Marker(id); !ok || !m.Enabled {
			t.Errorf("w01 gate %s: found %v enabled %v, want enabled", id, ok, m.Enabled)
		}
	}
	gate, ok := w01.Marker("gate_qh_bs")
	if !ok {
		t.Fatal("w01 has no gate_qh_bs")
	}
	var found bool
	for _, x := range r.exits["w02"] {
		if x.ID != "portal_bs_qh" {
			continue
		}
		found = true
		d := math.Hypot(float64(x.Arrival.X-gate.Center.X), float64(x.Arrival.Y-gate.Center.Y))
		if d <= float64(gate.RadiusMM) || d > 15_000 {
			t.Errorf("portal_bs_qh lands %.0f mm from gate_qh_bs (radius %d mm), want outside the circle and within 15 m", d, gate.RadiusMM)
		}
		if !w01.Standable(x.Arrival) {
			t.Errorf("portal_bs_qh lands at %v, not standable on w01", x.Arrival)
		}
	}
	if !found {
		t.Error("w02 has no exit portal_bs_qh")
	}
}

// P2/D.md 他方请求 2026-12-16：程鹤（npc_qh_05）的区域传送通山海城与黑水泽，两条路线都在本进程落地。
func TestChengHeTransportReachesCityAndMarsh(t *testing.T) {
	r, maps := regionRuntime(t)
	snap, _ := formalWorld(t)
	var svc string
	for _, row := range snap.ActiveRows("npc/npcs") {
		if row["npc_id"] != "npc_qh_05" {
			continue
		}
		for _, s := range stringsOf(row["service_ids"]) {
			for _, sr := range snap.ActiveRows("npc/shops") {
				if sr["service_id"] == s && sr["type"] == "TRANSPORT" {
					svc = s
				}
			}
		}
	}
	if svc == "" {
		t.Fatal("npc_qh_05 has no TRANSPORT service")
	}
	dests := map[port.MapID]bool{}
	for _, d := range r.teleports["w01"] {
		if !d.Runs || d.Here {
			t.Errorf("route %s from w01: runs %v here %v", d.Route, d.Runs, d.Here)
		}
		if !maps[string(d.Map)].Standable(d.Arrival) {
			t.Errorf("route %s lands at %v, not standable on %s", d.Route, d.Arrival, d.Map)
		}
		dests[d.Map] = true
	}
	if !dests["town01"] || !dests["w02"] {
		t.Errorf("w01 teleport destinations %v, want town01 and w02", dests)
	}
}

// 赤霄驿使 npc_cy_07 (24 §4, 总指挥 2026-12-25) sends players from 赤炎关 to
// 山海城's transport pad: the route runs from w03 and lands standable.
func TestW03TransportReachesCity(t *testing.T) {
	r, maps := regionRuntime(t)
	dests := map[port.MapID]bool{}
	for _, d := range r.teleports["w03"] {
		if !d.Runs || d.Here {
			t.Errorf("route %s from w03: runs %v here %v", d.Route, d.Runs, d.Here)
		}
		if !maps[string(d.Map)].Standable(d.Arrival) {
			t.Errorf("route %s lands at %v, not standable on %s", d.Route, d.Arrival, d.Map)
		}
		dests[d.Map] = true
	}
	if !dests["town01"] {
		t.Errorf("w03 teleport destinations %v, want town01", dests)
	}
}
