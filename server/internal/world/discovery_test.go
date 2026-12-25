package world

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// 已发现区域（总指挥 2026-12-25；02_requirements/09§7 地图迷雾按角色永久记录、15§11；ISS-321 进图即发现）：
// 角色进过的地图按角色记在数据库，快照下发由地图推出的区域（world/maps.region_id）。

// memDiscoveries is an in-memory port.MapDiscoveries: rows survive a leave
// and a rejoin like the database; readErr fails every read.
type memDiscoveries struct {
	mu      sync.Mutex
	rows    map[port.CharacterID][]port.MapID
	writes  []port.MapID
	readErr error
}

func newMemDiscoveries() *memDiscoveries {
	return &memDiscoveries{rows: map[port.CharacterID][]port.MapID{}}
}

func (m *memDiscoveries) DiscoveredMaps(_ context.Context, c port.CharacterID) ([]port.MapID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readErr != nil {
		return nil, m.readErr
	}
	return slices.Clone(m.rows[c]), nil
}

func (m *memDiscoveries) DiscoverMap(_ context.Context, c port.CharacterID, id port.MapID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes = append(m.writes, id)
	if !slices.Contains(m.rows[c], id) {
		m.rows[c] = append(m.rows[c], id)
	}
	return nil
}

func (m *memDiscoveries) mapsOf(c port.CharacterID) []port.MapID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.rows[c])
}

func (m *memDiscoveries) writeCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.writes)
}

// waitFor polls cond (the write runs on its own goroutine) for up to 2 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// discoveryHarness is the formal w01 harness with d wired.
func discoveryHarness(t *testing.T, d *memDiscoveries) *harness {
	t.Helper()
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: formalRuntime(t, Options{})}
	s, err := NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: h.rt, Discoveries: d})
	if err != nil {
		t.Fatal(err)
	}
	h.s = s
	return h
}

// The runtime binds every world/maps row's region.
func TestAssembleBindsMapRegions(t *testing.T) {
	rt := formalRuntime(t, Options{})
	want := map[port.MapID]string{"w01": "qingqiu", "w02": "heishui", "w03": "chiyan", "town01": "hub"}
	for m, r := range want {
		if got := rt.regions[m]; got != r {
			t.Errorf("region of %s = %q, want %q", m, got, r)
		}
	}
}

// The join snapshot carries the regions of the recorded maps plus the
// current map's, sorted, and the entered map is recorded.
func TestJoinSnapshotCarriesDiscoveredRegions(t *testing.T) {
	d := newMemDiscoveries()
	d.rows[1] = []port.MapID{"w03", "w02", "town01"}
	h := discoveryHarness(t, d)
	res, err := h.join(1, "c-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Snapshot.GetDiscoveredRegionIds(), []string{"chiyan", "heishui", "hub", "qingqiu"}; !slices.Equal(got, want) {
		t.Fatalf("discovered regions %v, want %v", got, want)
	}
	if got, want := res.Snapshot.GetDiscoveredMapIds(), []string{"town01", "w01", "w02", "w03"}; !slices.Equal(got, want) {
		t.Fatalf("discovered maps %v, want %v", got, want)
	}
	waitFor(t, "w01 recorded", func() bool { return slices.Contains(d.mapsOf(1), "w01") })
}

// A character with no rows (existing before discovery was recorded) gets
// the current map's region and the default maps' (start map w01 and main
// city town01, ISS-321 总指挥 2026-12-25) at once, all of them backfilled.
func TestJoinWithoutRowsBackfillsCurrentMap(t *testing.T) {
	d := newMemDiscoveries()
	h := discoveryHarness(t, d)
	res, err := h.join(1, "c-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Snapshot.GetDiscoveredRegionIds(); !slices.Equal(got, []string{"hub", "qingqiu"}) {
		t.Fatalf("discovered regions %v, want [hub qingqiu]", got)
	}
	if got := res.Snapshot.GetDiscoveredMapIds(); !slices.Equal(got, []string{"town01", "w01"}) {
		t.Fatalf("discovered maps %v, want [town01 w01]", got)
	}
	waitFor(t, "w01 and town01 backfilled", func() bool { return sortedEqual(d.mapsOf(1), "town01", "w01") })
}

// Fog is not worth refusing a login: a failed read still joins, with the
// current region and the default maps' only.
func TestJoinDiscoveryReadFailureStillJoins(t *testing.T) {
	d := newMemDiscoveries()
	d.readErr = errors.New("db down")
	h := discoveryHarness(t, d)
	res, err := h.join(1, "c-1")
	if err != nil {
		t.Fatalf("join refused: %v", err)
	}
	if got := res.Snapshot.GetDiscoveredRegionIds(); !slices.Equal(got, []string{"hub", "qingqiu"}) {
		t.Fatalf("discovered regions %v, want [hub qingqiu]", got)
	}
}

// discoveryTravel is the handoff fixture with regions on its two maps and d
// wired; character 9 joined test_city.
func discoveryTravel(t *testing.T, d *memDiscoveries) *travelRig {
	t.Helper()
	return travelHarnessDeps(t, func(src fixtureSource) {
		for _, row := range src.extra["world/maps"] {
			switch row["map_id"] {
			case string(cityMap):
				row["region_id"] = "t_city"
			case string(marshMap):
				row["region_id"] = "t_marsh"
			}
		}
	}, func(dp *Deps) { dp.Discoveries = d })
}

// mapChangeSnapshot is the MAP_CHANGE snapshot among frames (nil: none).
func mapChangeSnapshot(list []*pb.Envelope) *pb.WorldSnapshot {
	for _, env := range list {
		if s := env.GetWorldSnapshot(); s != nil && s.GetReason() == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE {
			return s
		}
	}
	return nil
}

// Entering another map adds its region to the MAP_CHANGE snapshot and
// records the map; walking back in again writes nothing new.
func TestMapChangeDiscoversRegion(t *testing.T) {
	d := newMemDiscoveries()
	r := discoveryTravel(t, d)
	waitFor(t, "city recorded", func() bool { return slices.Contains(d.mapsOf(9), cityMap) })
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatalf("still on %s", r.mapOf(9))
	}
	r.settle(5)
	snap := mapChangeSnapshot(r.dl.take("c-9"))
	if snap == nil {
		t.Fatal("no MAP_CHANGE snapshot")
	}
	if got, want := snap.GetDiscoveredRegionIds(), []string{"hub", "qingqiu", "t_city", "t_marsh"}; !slices.Equal(got, want) {
		t.Fatalf("discovered regions %v, want %v", got, want)
	}
	if got, want := snap.GetDiscoveredMapIds(), []string{string(cityMap), string(marshMap), "town01", "w01"}; !slices.Equal(got, want) {
		t.Fatalf("discovered maps %v, want %v", got, want)
	}
	waitFor(t, "marsh recorded", func() bool { return slices.Contains(d.mapsOf(9), marshMap) })
	if got := d.mapsOf(9); len(got) != 4 {
		t.Fatalf("rows %v, want city, marsh and the two default maps once each", got)
	}
}

// The record survives a reconnect: after leaving on test_marsh the rejoin
// snapshot still lists test_city's region, read from the store.
func TestDiscoveredRegionsSurviveReconnect(t *testing.T) {
	d := newMemDiscoveries()
	r := discoveryTravel(t, d)
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatalf("still on %s", r.mapOf(9))
	}
	waitFor(t, "marsh recorded", func() bool { return slices.Contains(d.mapsOf(9), marshMap) })
	if _, err := r.leave(9, "c-9", port.LeaveDisconnect); err != nil {
		t.Fatal(err)
	}
	res, err := r.join(9, "c-9b")
	if err != nil {
		t.Fatal(err)
	}
	if res.Snapshot.GetMapId() != string(marshMap) {
		t.Fatalf("rejoined on %s", res.Snapshot.GetMapId())
	}
	if got, want := res.Snapshot.GetDiscoveredRegionIds(), []string{"hub", "qingqiu", "t_city", "t_marsh"}; !slices.Equal(got, want) {
		t.Fatalf("discovered regions after reconnect %v, want %v", got, want)
	}
	if d.writeCount() < 3 {
		t.Fatalf("rejoin did not re-record its map (writes %d)", d.writeCount())
	}
}
