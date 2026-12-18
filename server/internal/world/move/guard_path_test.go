package move_test

import (
	"math"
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

// w01 is the baked w01 map (since layout v2, DEC-173, blk_qh_1 is an
// irregular outline about (4,60)–(21,104) metres; see data/maps/w01/map.yaml).
func w01(t testing.TB) *mapdata.Map {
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
		w01Map.m, w01Map.err = mapdata.Load(res.Bake, mapdata.Options{Scene: mapdata.Scene{MapID: "w01", SceneType: "FIELD", NavmeshVersion: 3}})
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
	// The east face of blk_qh_1 is the chain (18.7,63.6) → … → (20.8,98.4) m
	// (11 edges, ~35 m). offset is that chain moved 100 mm outward (mitred at
	// the vertices; ≥99 mm clear after rounding to mm).
	face := []geom.Pt{{X: 18_700, Y: 63_600}, {X: 19_000, Y: 66_700}, {X: 19_200, Y: 69_900}, {X: 18_600, Y: 73_100},
		{X: 18_800, Y: 76_300}, {X: 18_900, Y: 79_400}, {X: 19_900, Y: 82_500}, {X: 20_000, Y: 85_700},
		{X: 19_400, Y: 88_900}, {X: 19_600, Y: 92_100}, {X: 19_700, Y: 95_200}, {X: 20_800, Y: 98_400}}
	offset := []geom.Pt{{X: 18_800, Y: 63_590}, {X: 19_100, Y: 66_692}, {X: 19_301, Y: 69_906}, {X: 18_701, Y: 73_106},
		{X: 18_900, Y: 76_295}, {X: 18_999, Y: 79_383}, {X: 20_000, Y: 82_483}, {X: 20_100, Y: 85_708},
		{X: 19_501, Y: 88_906}, {X: 19_700, Y: 92_095}, {X: 19_799, Y: 95_182}, {X: 20_895, Y: 98_367}}
	for i := 1; i < len(face); i++ {
		if m.SegmentBlocked(offset[i-1], offset[i]) || !m.SegmentBlocked(face[i-1], face[i]) {
			t.Fatalf("fixture: offset edge %d should be clear and the edge itself blocked", i)
		}
	}
	g, r := guardAt(t, offset[0])
	k := int64(0)
	for i := 1; i < len(offset); i++ {
		a, b := offset[i-1], offset[i]
		steps := max(1, int64(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))/250) // ≤250 mm a tick
		for s := int64(1); s <= steps; s++ {
			k++
			p := geom.Pt{X: a.X + (b.X-a.X)*s/steps, Y: a.Y + (b.Y-a.Y)*s/steps}
			now := num.Millis(50 * k)
			if v := g.Check(r, now, speed, p, p, k%10 == 0, m); v.Reason != 0 || v.Rejected {
				t.Fatalf("edge %d step %d at %v: %+v", i, s, p, v)
			}
			g.Record(p, now)
		}
	}
}

// SEC-002: cutting the blocker's corner is BLOCKED, rejected (a violation)
// and pulled back.
func TestGuardCornerCutBlockedSEC002(t *testing.T) {
	m := w01(t)
	from, to := geom.Pt{X: 21_200, Y: 96_800}, geom.Pt{X: 20_000, Y: 100_000} // ~0.7 m across the corner (20.8,98.4)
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
