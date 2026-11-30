package nav_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata/nav"
)

// simplify drops interior points collinear with their neighbours (the path
// from Finder.Path is already straightened against the edge table).
func simplify(p []mapdata.Point) []mapdata.Point {
	if len(p) < 3 {
		return p
	}
	out := []mapdata.Point{p[0]}
	for i := 1; i < len(p)-1; i++ {
		if geom.Cross(out[len(out)-1], p[i], p[i+1]) != 0 {
			out = append(out, p[i])
		}
	}
	return append(out, p[len(p)-1])
}

func pathMaxPoints(t *testing.T) int64 {
	t.Helper()
	data := filepath.Join("..", "..", "..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))}).
		Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	ac, err := bind.BindAntiCheat(snap)
	if err != nil {
		t.Fatal(err)
	}
	return ac.PathMaxPoints
}

// DEC-2026-129②: on w01 the path from the camp spawn point to the farthest
// spawn pool, found on the 0.5 m grid the client also uses, straightened
// and without collinear points, fits in path_max_points waypoints (the
// current position is not a waypoint). If it does not, the placeholder is
// wrong, not this test.
func TestW01LongestPathFitsPathMaxPoints(t *testing.T) {
	m := w01(t)
	spawns := m.SpawnPoints()
	if len(spawns) == 0 {
		t.Fatal("w01 has no spawn point")
	}
	from := spawns[0].Center
	var to mapdata.Point
	var best int64 = -1
	for _, c := range m.SpawnCircles() {
		if d := geom.Dist2(from, c.Center); d > best {
			best, to = d, c.Center
		}
	}
	path, err := nav.NewFinder(nav.NewMesh(m)).Path(from, to, nil)
	if err != nil {
		t.Fatal(err)
	}
	wps := len(simplify(path)) - 1
	limit := pathMaxPoints(t)
	t.Logf("w01 %v → %v: %d waypoints (limit %d)", from, to, wps, limit)
	if int64(wps) > limit {
		t.Fatalf("%d waypoints over path_max_points %d", wps, limit)
	}
}
