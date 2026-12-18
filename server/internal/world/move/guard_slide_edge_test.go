package move_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// Edge cases of the wall-slide path check (review 2026-12-18).

// A claim just past a wall thinner than the slide tolerance: the slide
// stops in the skin before the wall, within tolerance of the claim, but the
// last hop to the claim crosses the wall.
func TestGuardSlideThinnerThanToleranceBlocked(t *testing.T) {
	wall := walls{{{X: 101_000, Y: 0}, {X: 101_002, Y: 200_000}}} // 2 mm thick
	from, claim := geom.Pt{X: 100_999, Y: 100_000}, geom.Pt{X: 101_004, Y: 100_000}
	if !wall.Standable(from) || !wall.Standable(claim) || !wall.SegmentBlocked(from, claim) {
		t.Fatal("fixture: both sides outside the 2 mm wall")
	}
	g, r := guardAt(t, from)
	if v := g.Check(r, 50, speed, from, claim, false, wall); v.Reason != reasonBlocked || !v.Rejected {
		t.Fatalf("2 mm past a 2 mm wall: %+v", v)
	}
}

// With fewer slide steps than the convex corner needs the repro claim is
// BLOCKED: steps are bounded.
func TestGuardSlideStepsExhaustedBlocked(t *testing.T) {
	m := w01(t)
	r := formalRules(t)
	r.Slide.Steps = 1
	g := &move.Guard{}
	g.Init(&r, cornerClaim200, 0, speed)
	g.Record(cornerBefore, 50)
	if v := g.Check(&r, 200, speed, cornerBefore, cornerClaim201, false, m); v.Reason != reasonBlocked {
		t.Fatalf("one slide step round the corner: %+v", v)
	}
}

// A nearest authoritative point beyond the bucket cap does not rescue a
// claim blocked from the previous claim, even when a slide from it reaches.
func TestGuardSlideNearBeyondCapNoRescue(t *testing.T) {
	wall := walls{{{X: 101_000, Y: 0}, {X: 101_200, Y: 200_000}}}
	g, r := guardAt(t, home)
	far := geom.Pt{X: 102_000, Y: 107_000} // 7 m from the claim, cap 6 m
	g.Placed(r, far, 10)
	if v := g.Check(r, 50, speed, far, east(2000), false, wall); v.Reason != reasonBlocked || v.From != home {
		t.Fatalf("near beyond the cap: %+v", v)
	}
}

// denseWalls is a row of 40 small posts (160 edges) either side of the
// corridor y = 100 m, more than the guard's initial wall scratch holds.
func denseWalls() walls {
	var w walls
	for i := int64(0); i < 20; i++ {
		x := home.X + 100*i
		w = append(w, [2]geom.Pt{{X: x, Y: home.Y + 50}, {X: x + 20, Y: home.Y + 70}},
			[2]geom.Pt{{X: x, Y: home.Y - 70}, {X: x + 20, Y: home.Y - 50}})
	}
	return w
}

// Dense walls grow the scratch once; after that the check allocates
// nothing.
func TestGuardSlideDenseWallsAllocs(t *testing.T) {
	var terr move.Terrain = denseWalls()
	g, r := guardAt(t, home)
	now := num.Millis(0)
	claims := [2]geom.Pt{east(1500), home}
	for i := 0; i < 4; i++ {
		now += 400
		if v := g.Check(r, now, speed, home, claims[i%2], false, terr); v.Rejected {
			t.Fatalf("claim %d: %+v", i, v)
		}
	}
	i := 0
	allocs := testing.AllocsPerRun(200, func() {
		now += 400
		g.Check(r, now, speed, home, claims[i%2], false, terr)
		i++
	})
	if allocs != 0 {
		t.Fatalf("%.1f allocs per check", allocs)
	}
}

// BenchmarkMoveValidateSlideDense is a slide path check among 160 edges.
func BenchmarkMoveValidateSlideDense(b *testing.B) {
	var terr move.Terrain = denseWalls()
	r := formalRules(b)
	g := &move.Guard{}
	g.Init(&r, home, 0, speed)
	now := num.Millis(0)
	claims := [2]geom.Pt{east(1500), home}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now += 400
		g.Check(&r, now, speed, home, claims[i%2], false, terr)
	}
}

// path_check.slide_* out of range is refused (the schema carries the same
// bounds).
func TestGuardRulesFromSlideBounds(t *testing.T) {
	formalRules(t)
	for name, edit := range map[string]func(*bind.AntiCheat){
		"steps 0":         func(a *bind.AntiCheat) { a.PathSlideMaxSteps = 0 },
		"steps 9":         func(a *bind.AntiCheat) { a.PathSlideMaxSteps = 9 },
		"tolerance -1":    func(a *bind.AntiCheat) { a.PathSlideTolerance = -1 },
		"tolerance 51 mm": func(a *bind.AntiCheat) { a.PathSlideTolerance = 51 },
		"detour -1":       func(a *bind.AntiCheat) { a.PathSlideDetour = -1 },
		"detour 501 mm":   func(a *bind.AntiCheat) { a.PathSlideDetour = 501 },
	} {
		ac := formalAC.ac
		edit(&ac)
		if _, err := move.GuardRulesFrom(ac, 20); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
