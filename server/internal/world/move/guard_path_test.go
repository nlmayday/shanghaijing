package move_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// P1-A05: after the budget, a claimed segment is checked against the
// map's blockers and bounds (05_technology/01 §8.1 “路径”).

const (
	reasonBlocked     = pb.CorrectionReason_CORRECTION_REASON_BLOCKED
	reasonOutOfBounds = pb.CorrectionReason_CORRECTION_REASON_OUT_OF_BOUNDS
)

var w01Map struct {
	once sync.Once
	m    *mapdata.Map
	err  error
}

// w01 is the baked w01 map (blk_qh_1 is the quadrilateral
// (6,60) (18,62) (20,100) (6,104) metres).
func w01(t *testing.T) *mapdata.Map {
	t.Helper()
	w01Map.once.Do(func() {
		src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "maps", "w01", "map.yaml"))
		if err != nil {
			w01Map.err = err
			return
		}
		res, err := mapbake.Bake(src, mapbake.Rules{})
		if err != nil {
			w01Map.err = err
			return
		}
		w01Map.m, w01Map.err = mapdata.Load(res.Bake, mapdata.Options{Scene: mapdata.Scene{MapID: "w01", SceneType: "FIELD", NavmeshVersion: 1}})
	})
	if w01Map.err != nil {
		t.Fatal(w01Map.err)
	}
	return w01Map.m
}

func guardAt(t *testing.T, at geom.Pt) (*move.Guard, *move.GuardRules) {
	t.Helper()
	r := formalRules(t)
	g := &move.Guard{}
	g.Init(&r, at, 0, speed)
	return g, &r
}

// SEC-002: walking along a blocker edge 100 mm outside it, claims and the
// authority's path alike, is never rejected.
func TestGuardAlongBlockerEdgeSEC002(t *testing.T) {
	m := w01(t)
	// The east edge of blk_qh_1 runs (18,62) → (20,100) m; its outward
	// normal is (38,−2)/|…|, so 100 mm out is (+100, −5) mm.
	a, b := geom.Pt{X: 18_100, Y: 61_995}, geom.Pt{X: 20_100, Y: 99_995}
	if m.SegmentBlocked(a, b) || !m.SegmentBlocked(geom.Pt{X: 18_000, Y: 62_000}, geom.Pt{X: 20_000, Y: 100_000}) {
		t.Fatal("fixture: the offset line should be clear and the edge itself blocked")
	}
	g, r := guardAt(t, a)
	const steps = 152 // 38 m at 250 mm a tick
	for k := int64(1); k <= steps; k++ {
		p := geom.Pt{X: a.X + (b.X-a.X)*k/steps, Y: a.Y + (b.Y-a.Y)*k/steps}
		now := num.Millis(50 * k)
		if v := g.Check(r, now, speed, p, p, k%10 == 0, m); v.Reason != 0 || v.Rejected {
			t.Fatalf("step %d at %v: %+v", k, p, v)
		}
		g.Record(p, now)
	}
}

// SEC-002: cutting the blocker's corner is BLOCKED, rejected (a violation)
// and pulled back.
func TestGuardCornerCutBlockedSEC002(t *testing.T) {
	m := w01(t)
	from, to := geom.Pt{X: 20_500, Y: 99_000}, geom.Pt{X: 19_500, Y: 101_000} // through the vertex (20,100)
	if !m.Standable(from) || !m.Standable(to) || !m.SegmentBlocked(from, to) {
		t.Fatal("fixture: both ends outside blk_qh_1, the segment through its corner")
	}
	g, r := guardAt(t, from)
	v := g.Check(r, 50, speed, from, to, false, m)
	if v.Reason != reasonBlocked || !v.Rejected || !v.Violation || v.From != from || v.To != to {
		t.Fatalf("corner cut: %+v", v)
	}
}

// SEC-002: through a wall (a 0.2 m wall here, within the budget) is BLOCKED.
func TestGuardThroughWallBlockedSEC002(t *testing.T) {
	wall := field{size: geom.Pt{X: 2_000_000, Y: 2_000_000}, block: [2]geom.Pt{{X: 101_000, Y: 0}, {X: 101_200, Y: 200_000}}}
	g, r := newGuard(t)
	if v := g.Check(r, 50, speed, home, east(2000), false, wall); v.Reason != reasonBlocked || !v.Rejected || !v.Violation {
		t.Fatalf("through the wall: %+v", v)
	}
	if v := g.Check(r, 100, speed, home, east(900), false, wall); v.Rejected || v.Reason != 0 {
		t.Fatalf("up to the wall: %+v", v)
	}
}

// A claim outside the map is OUT_OF_BOUNDS and rejected.
func TestGuardOutOfBounds(t *testing.T) {
	edge := geom.Pt{X: 300, Y: 100_000}
	g, r := guardAt(t, edge)
	v := g.Check(r, 50, speed, edge, geom.Pt{X: -500, Y: 100_000}, false, open)
	if v.Reason != reasonOutOfBounds || !v.Rejected || !v.Violation {
		t.Fatalf("outside the map: %+v", v)
	}
}

// A deviation beyond client_correction_m on clear ground is corrected
// (DRIFT) and not a violation.
func TestGuardDriftNotViolation(t *testing.T) {
	g, r := newGuard(t)
	v := g.Check(r, 50, speed, home, geom.Pt{X: home.X, Y: home.Y + 2000}, false, open)
	if v.Reason != reasonDrift || v.Rejected || v.Violation {
		t.Fatalf("2 m drift: %+v", v)
	}
}
