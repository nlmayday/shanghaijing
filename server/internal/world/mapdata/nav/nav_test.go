package nav_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata/nav"
)

// P1-A02: A* on the 0.5 m navigation grid. A found path is a polyline whose
// every segment passes the edge-table judgement (data/maps/README.md §4.3);
// no path is a definite ErrUnreachable.

var mapsDir = filepath.Join("..", "..", "..", "..", "..", "data", "maps")

func load(t testing.TB, bake []byte, mapID string) *mapdata.Map {
	t.Helper()
	m, err := mapdata.Load(bake, mapdata.Options{Scene: mapdata.Scene{MapID: mapID, SceneType: "FIELD", NavmeshVersion: 1}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func sample(t testing.TB) *mapdata.Map {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(mapsDir, "test_s05_square", "expected.bake.json"))
	if err != nil {
		t.Fatal(err)
	}
	return load(t, raw, "test_s05_square")
}

// bakeSource bakes an inline map source with the D-line baker.
func bakeSource(t testing.TB, src string) []byte {
	t.Helper()
	res, err := mapbake.Bake([]byte(src), mapbake.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	return res.Bake
}

var w01Cache struct {
	once sync.Once
	m    *mapdata.Map
	err  error
}

func w01(t testing.TB) *mapdata.Map {
	t.Helper()
	w01Cache.once.Do(func() {
		src, err := os.ReadFile(filepath.Join(mapsDir, "w01", "map.yaml"))
		if err != nil {
			w01Cache.err = err
			return
		}
		res, err := mapbake.Bake(src, mapbake.Rules{})
		if err != nil {
			w01Cache.err = err
			return
		}
		w01Cache.m, w01Cache.err = mapdata.Load(res.Bake, mapdata.Options{Scene: mapdata.Scene{MapID: "w01", SceneType: "FIELD", NavmeshVersion: 3}}) // layout v2 (DEC-173), solid props (P2-D18)
	})
	if w01Cache.err != nil {
		t.Fatal(w01Cache.err)
	}
	return w01Cache.m
}

func assertPath(t *testing.T, m *mapdata.Map, path []mapdata.Point, a, b mapdata.Point) {
	t.Helper()
	if len(path) < 2 || path[0] != a || path[len(path)-1] != b {
		t.Fatalf("path %v does not run from %v to %v", path, a, b)
	}
	for i := 1; i < len(path); i++ {
		if m.SegmentBlocked(path[i-1], path[i]) {
			t.Errorf("segment %d %v→%v is blocked", i, path[i-1], path[i])
		}
	}
}

func TestPathAroundBlocker(t *testing.T) {
	m := sample(t)
	f := nav.NewFinder(nav.NewMesh(m))
	a, b := mapdata.Point{X: 6000, Y: 7000}, mapdata.Point{X: 14000, Y: 7000}
	if !m.SegmentBlocked(a, b) {
		t.Fatal("fixture: the straight line should be blocked")
	}
	path, err := f.Path(a, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(path) < 3 {
		t.Errorf("path %v has no turn around blk_wall", path)
	}
	assertPath(t, m, path, a, b)

	// The same query again gives the same polyline (deterministic, reused scratch).
	again, err := f.Path(a, b, nil)
	if err != nil || len(again) != len(path) {
		t.Fatalf("second query %v, %v", again, err)
	}
	for i := range path {
		if again[i] != path[i] {
			t.Fatalf("second query differs at %d: %v vs %v", i, again[i], path[i])
		}
	}
}

func TestPathStraightWhenClear(t *testing.T) {
	m := sample(t)
	f := nav.NewFinder(nav.NewMesh(m))
	a, b := mapdata.Point{X: 7500, Y: 3000}, mapdata.Point{X: 7500, Y: 11000}
	path, err := f.Path(a, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(path) != 2 {
		t.Errorf("clear line gave %v, want the two endpoints", path)
	}
}

func TestPathBesideSlantedEdge(t *testing.T) {
	// Both ends sit in cells whose centres are blocked by the hypotenuse.
	m := sample(t)
	f := nav.NewFinder(nav.NewMesh(m))
	a, b := mapdata.Point{X: 16177, Y: 14177}, mapdata.Point{X: 13000, Y: 11000}
	path, err := f.Path(a, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertPath(t, m, path, a, b)
}

const boxedMap = `map_id: test_boxed
format_version: 1
navmesh_version: 1
sources: [test]
size_m: {x_m: 20, y_m: 20}
blockers:
  - {id: box_s, polygon: [[8, 8], [14, 8], [14, 9], [8, 9]]}
  - {id: box_n, polygon: [[8, 13], [14, 13], [14, 14], [8, 14]]}
  - {id: box_w, polygon: [[8, 9], [9, 9], [9, 13], [8, 13]]}
  - {id: box_e, polygon: [[13, 9], [14, 9], [14, 13], [13, 13]]}
safe_zones: []
spawn_points:
  - {id: sp, x_m: 2, y_m: 2, radius_m: 1, rotation_deg: 0}
respawn_points:
  - {id: rp, x_m: 3, y_m: 2, radius_m: 1, rotation_deg: 0}
spawn_circles: []
routes: []
`

func TestPathUnreachable(t *testing.T) {
	m := load(t, bakeSource(t, boxedMap), "test_boxed")
	f := nav.NewFinder(nav.NewMesh(m))
	a, inBox := mapdata.Point{X: 2000, Y: 2000}, mapdata.Point{X: 11000, Y: 11000}
	if !m.Standable(inBox) {
		t.Fatal("fixture: the inside of the box should be standable")
	}
	if _, err := f.Path(a, inBox, nil); !errors.Is(err, nav.ErrUnreachable) {
		t.Errorf("walled-in target: err %v, want ErrUnreachable", err)
	}
	if _, err := f.Path(a, mapdata.Point{X: 8500, Y: 11000}, nil); !errors.Is(err, nav.ErrUnreachable) {
		t.Errorf("target inside a blocker: err %v, want ErrUnreachable", err)
	}
	if _, err := f.Path(a, mapdata.Point{X: -5, Y: 0}, nil); !errors.Is(err, nav.ErrUnreachable) {
		t.Errorf("target off the map: err %v, want ErrUnreachable", err)
	}
	// A reachable target right after a failure still works.
	path, err := f.Path(a, mapdata.Point{X: 18000, Y: 18000}, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertPath(t, m, path, a, mapdata.Point{X: 18000, Y: 18000})
}

// path40 runs 40 m in a straight line from east of blk_qh_1 to the corridor
// west of it; the line crosses the blocker, so A* has to go round.
var path40A, path40B = mapdata.Point{X: 25000, Y: 58000}, mapdata.Point{X: 1000, Y: 90000}

func TestPathW01Detour(t *testing.T) {
	m := w01(t)
	if !m.SegmentBlocked(path40A, path40B) {
		t.Fatal("fixture: the 40 m line should cross blk_qh_1")
	}
	path, err := nav.NewFinder(nav.NewMesh(m)).Path(path40A, path40B, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertPath(t, m, path, path40A, path40B)
}

func TestPathDoesNotAllocate(t *testing.T) {
	m := w01(t)
	f := nav.NewFinder(nav.NewMesh(m))
	buf := make([]mapdata.Point, 0, 64)
	if _, err := f.Path(path40A, path40B, buf); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(20, func() {
		if _, err := f.Path(path40A, path40B, buf[:0]); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Errorf("Path allocates %v times per call", allocs)
	}
}

func BenchmarkPath40m(b *testing.B) {
	m := w01(b)
	f := nav.NewFinder(nav.NewMesh(m))
	buf := make([]mapdata.Point, 0, 64)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var err error
		if buf, err = f.Path(path40A, path40B, buf[:0]); err != nil {
			b.Fatal(err)
		}
	}
}
