package world

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ISS-321 补充裁决（总指挥 2026-12-25）：出生图（NEW-CHARACTER-SPAWN-V1 的 map_id，w01）与主城（同一参数集的
// hub_map_id，town01）对每个角色默认已发现；每条进图路径（ENTER、RESUME、区域出口、传送员传送、GM 跨实例传送）
// 都写入所到地图。

// sortedEqual reports whether got holds exactly want, any order.
func sortedEqual(got []port.MapID, want ...port.MapID) bool {
	g := slices.Clone(got)
	slices.Sort(g)
	w := slices.Clone(want)
	slices.Sort(w)
	return slices.Equal(g, w)
}

// The runtime reads the default discovered maps from NEW-CHARACTER-SPAWN-V1:
// the start map and the main city, sorted.
func TestAssembleBindsDefaultDiscoveredMaps(t *testing.T) {
	rt := formalRuntime(t, Options{})
	if got, want := rt.defaultMaps, []port.MapID{"town01", "w01"}; !slices.Equal(got, want) {
		t.Fatalf("default discovered maps %v, want %v", got, want)
	}
}

// A brand-new character's first snapshot already lists the start map and
// the main city, and both are written.
func TestNewCharacterFirstSnapshotHasDefaultMaps(t *testing.T) {
	d := newMemDiscoveries()
	h := discoveryHarness(t, d)
	res, err := h.join(7, "c-7")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Snapshot.GetDiscoveredMapIds(), []string{"town01", "w01"}; !slices.Equal(got, want) {
		t.Fatalf("first snapshot maps %v, want %v", got, want)
	}
	if got, want := res.Snapshot.GetDiscoveredRegionIds(), []string{"hub", "qingqiu"}; !slices.Equal(got, want) {
		t.Fatalf("first snapshot regions %v, want %v", got, want)
	}
	waitFor(t, "defaults recorded", func() bool { return sortedEqual(d.mapsOf(7), "town01", "w01") })
}

// A character recorded before the defaults existed gets the missing
// default written at its next join (RESUME is a join too).
func TestJoinBackfillsMissingDefaultMap(t *testing.T) {
	d := newMemDiscoveries()
	d.rows[1] = []port.MapID{"w01", "w03"}
	h := discoveryHarness(t, d)
	res, err := h.join(1, "c-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Snapshot.GetDiscoveredMapIds(), []string{"town01", "w01", "w03"}; !slices.Equal(got, want) {
		t.Fatalf("maps %v, want %v", got, want)
	}
	waitFor(t, "town01 recorded", func() bool { return slices.Contains(d.mapsOf(1), "town01") })
}

// A transport NPC teleport to another map records the destination.
func TestTeleportRecordsDiscovery(t *testing.T) {
	d := newMemDiscoveries()
	r := discoveryTravel(t, d)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	r.sendTeleport()
	r.kernel.release()
	if !r.waitMap(9, marshMap, 400) {
		t.Fatalf("still on %s", r.mapOf(9))
	}
	waitFor(t, "marsh recorded", func() bool { return slices.Contains(d.mapsOf(9), marshMap) })
}

// A GM teleport into another instance records the destination map.
func TestGMCrossTeleportRecordsDiscovery(t *testing.T) {
	d := newMemDiscoveries()
	r := discoveryTravel(t, d)
	res, err := r.teleport(gmA, 9, string(marshMap)+"#1", &pb.Vec2{XMm: int32(marshArrival.X), YMm: int32(marshArrival.Y)})
	if err != nil {
		t.Fatalf("teleport %v %v", res, err)
	}
	waitFor(t, "marsh recorded", func() bool { return slices.Contains(d.mapsOf(9), marshMap) })
	snap := mapChangeSnapshot(r.dl.take("c-9"))
	if snap == nil || !slices.Contains(snap.GetDiscoveredMapIds(), string(marshMap)) {
		t.Fatalf("MAP_CHANGE snapshot %v lacks %s", snap.GetDiscoveredMapIds(), marshMap)
	}
}
