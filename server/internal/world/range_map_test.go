package world

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/prototext"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapview"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P1-D15 follow-up (总指挥 2026-12-29): the default test range is the map
// data/maps/test_range (type TEST_RANGE), not an arena synthesized in code,
// and maps of that type stay out of every list a player sees.

// configuredRangeSize is size_m of data/maps/test_range/map.yaml in mm.
func configuredRangeSize(t *testing.T) geom.Pt {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "data", "maps", "test_range", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	size, _ := doc.(map[string]any)["size_m"].(map[string]any)
	x, okX := mapsrc.MM(size["x_m"])
	y, okY := mapsrc.MM(size["y_m"])
	if !okX || !okY {
		t.Fatalf("size_m %v", size)
	}
	return geom.Pt{X: x, Y: y}
}

// After entering the default range, its field is the configured size and
// the client is told the test range bake's content hash.
func TestDefaultRangeIsMapData(t *testing.T) {
	h := newRangeHarness(t)
	size := configuredRangeSize(t)
	id := h.mustRange(gmA)
	if !strings.HasPrefix(id, string(DefaultRangeMap)+"#r") {
		t.Fatalf("range instance %s", id)
	}
	h.dl.take("c1")
	if _, err := h.teleport(gmA, char, id, &pb.Vec2{XMm: int32(size.X - 500), YMm: int32(size.Y - 500)}); err != nil {
		t.Fatalf("into the far corner of the configured field: %v", err)
	}
	snap := h.mapChange("c1")
	if snap.GetMapId() != string(DefaultRangeMap) || snap.GetMapContentHash() != formal.rngHash {
		t.Fatalf("snapshot map %q hash %q, want %q %q", snap.GetMapId(), snap.GetMapContentHash(), DefaultRangeMap, formal.rngHash)
	}
	if _, err := h.teleport(gmA, char, id, &pb.Vec2{XMm: int32(size.X + 1000), YMm: int32(size.Y / 2)}); err == nil {
		t.Fatal("a point outside the configured field accepted")
	}
	if got := h.rt.rangeMaps[DefaultRangeMap].in.Map.Size(); got != size {
		t.Fatalf("range field %v, configured %v", got, size)
	}
}

// Without the test range map loaded, the default range does not open (no
// synthesized fallback field).
func TestDefaultRangeNeedsMapData(t *testing.T) {
	snap, w01 := formalWorld(t)
	rt, err := Assemble(snap, Options{Maps: []MapInput{{Map: w01, ContentHash: "w01-hash"}}, DebugUnlock: true})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	h.s = h.service()
	if _, err := h.openRange(gmA, ""); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN {
		t.Fatalf("default range without its map: %v", err)
	}
}

// A TEST_RANGE map runs no open line and is in no player-visible list:
// map views (regions, sites, waystones), teleport routes, discovery.
func TestTestRangeMapsOutOfPlayerLists(t *testing.T) {
	h := newRangeHarness(t)
	rt := h.rt
	if _, ok := rt.maps[DefaultRangeMap]; ok || slices.Contains(rt.order, DefaultRangeMap) {
		t.Fatal("test range runs as an open map")
	}
	if _, ok := rt.rangeMaps[DefaultRangeMap]; !ok {
		t.Fatal("test range field not loaded")
	}
	if _, ok := h.s.instanceByID(instanceID(DefaultRangeMap)); ok {
		t.Fatal("test range has an open line")
	}
	if _, ok := rt.mapSites[DefaultRangeMap]; ok {
		t.Fatal("test range has map view sites")
	}
	if _, ok := rt.atlas.MapRegion[string(DefaultRangeMap)]; ok {
		t.Fatal("test range in the atlas")
	}
	if _, ok := rt.teleports[DefaultRangeMap]; ok {
		t.Fatal("teleports leave the test range")
	}
	for from, ds := range rt.teleports {
		for id, d := range ds {
			if d.Map == DefaultRangeMap {
				t.Fatalf("teleport %s on %s lands on the test range", id, from)
			}
		}
	}
	every := mapview.Player{Maps: []string{"w01", string(DefaultRangeMap)}}
	for _, w := range rt.atlas.Waystones {
		every.Waystones = append(every.Waystones, w.ID)
	}
	for id := range rt.maps {
		view := prototext.Format(mapview.Build(rt.atlas, string(id), rt.mapSites[id], every))
		if strings.Contains(view, string(DefaultRangeMap)) {
			t.Fatalf("map view on %s names the test range:\n%s", id, view)
		}
	}
	if slices.Contains(rt.defaultMaps, DefaultRangeMap) {
		t.Fatal("test range among the default discovered maps")
	}
}
