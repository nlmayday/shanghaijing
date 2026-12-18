package move_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// The path check judges a claim by the wall-slide rule (总指挥 2026-12-18):
// a claim passes when sliding from the previous claim or from the nearest
// authoritative point toward it (geom.Slide, as Mover and the client
// predictor walk) ends within path_check.slide_tolerance_m of it, without a
// detour longer than path_check.slide_detour_m over the straight line.

// The diag-drift repro on the real w01 bake: blk_qh_1's east face turns at
// the convex corner (19.9, 82.5) m (blocker to the west). Claim seq 200
// hugs the edge above the corner, seq 201 the edge below it; the chord
// between them, and from a server point still above the corner, cuts the
// corner. Both used to be BLOCKED and snapped.
var (
	cornerClaim200 = geom.Pt{X: 19_922, Y: 83_146}
	cornerClaim201 = geom.Pt{X: 19_881, Y: 82_438}
	cornerBefore   = geom.Pt{X: 19_905, Y: 82_600} // server point above the corner
	cornerServer   = geom.Pt{X: 19_921, Y: 82_495} // the correction's position
)

func TestGuardSlideRoundConvexCornerW01(t *testing.T) {
	m := w01(t)
	if !m.SegmentBlocked(cornerClaim200, cornerClaim201) || !m.SegmentBlocked(cornerBefore, cornerClaim201) {
		t.Fatal("fixture: both chords to seq 201 should cut the corner")
	}
	for name, path := range map[string][]geom.Pt{
		"server above the corner": {cornerBefore},
		"server at claim 200":     nil,
		"server at correction":    {cornerServer},
	} {
		t.Run(name, func(t *testing.T) {
			g, r := guardAt(t, cornerClaim200)
			pos := cornerClaim200
			for i, p := range path {
				g.Record(p, num.Millis(50*(i+1)))
				pos = p
			}
			before := g.Balance()
			v := g.Check(r, 200, speed, pos, cornerClaim201, false, m)
			if v.Rejected || v.Reason == reasonBlocked {
				t.Fatalf("seq 201 round the convex corner: %+v", v)
			}
			// The charge is the reported displacement (claim to claim),
			// not the slide's length.
			if want := ceilDist(cornerClaim200, cornerClaim201); before-g.Balance() != want {
				t.Fatalf("charged %d, want the claim segment %d", before-g.Balance(), want)
			}
		})
	}
}

func ceilDist(a, b geom.Pt) int64 {
	d2 := geom.Dist2(a, b)
	d := int64(0)
	for d*d < d2 {
		d++
	}
	return d
}

// A claim into the west cliff, or across its corner (20.8, 98.4) m, stays
// BLOCKED.
func TestGuardSlideIntoW01CliffBlocked(t *testing.T) {
	m := w01(t)
	inside := geom.Pt{X: 19_500, Y: 83_000}
	if m.Standable(inside) {
		t.Fatal("fixture: inside blk_qh_1")
	}
	g, r := guardAt(t, cornerClaim200)
	if v := g.Check(r, 50, speed, cornerClaim200, inside, false, m); v.Reason != reasonBlocked || !v.Rejected {
		t.Fatalf("into the cliff: %+v", v)
	}
}

// A claim behind a thin wall: neither the straight line nor a slide gets
// there.
func TestGuardSlideThinWallBlocked(t *testing.T) {
	wall := walls{{{X: 101_000, Y: 0}, {X: 101_200, Y: 200_000}}}
	g, r := guardAt(t, home)
	if v := g.Check(r, 50, speed, home, east(2000), false, wall); v.Reason != reasonBlocked || !v.Rejected || !v.Violation {
		t.Fatalf("through the thin wall: %+v", v)
	}
	if v := g.Check(r, 100, speed, home, east(900), false, wall); v.Rejected || v.Reason != 0 {
		t.Fatalf("up to the wall: %+v", v)
	}
}

// A claim only reachable by sliding a long way round a wall (down its face
// 1 m to the end, then back round it) is BLOCKED: no "eventually
// reachable" acceptance.
func TestGuardSlideLongWayRoundBlocked(t *testing.T) {
	wall := walls{{{X: 101_000, Y: 97_000}, {X: 101_200, Y: 102_000}}}
	target := geom.Pt{X: 101_600, Y: 96_800}
	if !wall.SegmentBlocked(home, target) || !wall.Standable(target) {
		t.Fatal("fixture: target outside the wall, the chord through it")
	}
	g, r := guardAt(t, home)
	if v := g.Check(r, 50, speed, home, target, false, wall); v.Reason != reasonBlocked || !v.Rejected {
		t.Fatalf("long way round: %+v", v)
	}
}

// Sliding along a straight wall face: claims hugging the face pass.
func TestGuardSlideAlongWallFace(t *testing.T) {
	wall := walls{{{X: 101_000, Y: 0}, {X: 101_200, Y: 200_000}}}
	a, b := geom.Pt{X: 100_999, Y: 100_000}, geom.Pt{X: 100_999, Y: 99_000}
	g, r := guardAt(t, a)
	if v := g.Check(r, 50, speed, a, b, false, wall); v.Rejected || v.Reason != 0 {
		t.Fatalf("along the face: %+v", v)
	}
}

// slideGuard is a guard on w01 whose claims alternate round the convex
// corner (19.9, 82.5) m.
func slideGuard(tb testing.TB) (*move.Guard, *move.GuardRules, move.Terrain) {
	tb.Helper()
	var terr move.Terrain = w01(tb)
	r := formalRules(tb)
	g := &move.Guard{}
	g.Init(&r, cornerClaim200, 0, speed)
	g.Record(cornerBefore, 50)
	return g, &r, terr
}

// The slide path check allocates nothing (AGENTS.md §5 hot path).
func TestGuardSlideCheckAllocs(t *testing.T) {
	g, r, terr := slideGuard(t)
	now := num.Millis(0)
	claims := [2]geom.Pt{cornerClaim201, cornerClaim200}
	for i := 0; i < 4; i++ { // warm the wall buffer
		now += 200
		if v := g.Check(r, now, speed, cornerBefore, claims[i%2], false, terr); v.Rejected {
			t.Fatalf("claim %d: %+v", i, v)
		}
	}
	i := 0
	allocs := testing.AllocsPerRun(200, func() {
		now += 200
		g.Check(r, now, speed, cornerBefore, claims[i%2], false, terr)
		i++
	})
	if allocs != 0 {
		t.Fatalf("%.1f allocs per check", allocs)
	}
}

// BenchmarkMoveValidateSlide is one reported-position check whose path
// test slides round w01's convex corner (19.9, 82.5) m.
func BenchmarkMoveValidateSlide(b *testing.B) {
	g, r, terr := slideGuard(b)
	now := num.Millis(0)
	claims := [2]geom.Pt{cornerClaim201, cornerClaim200}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now += 200
		g.Check(r, now, speed, cornerBefore, claims[i%2], false, terr)
	}
}
