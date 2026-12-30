package botpolicy

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Unit tests of the recheck bots' policy helpers (P2-A10 ISS-375, P2-F04),
// shared by the local range recheck and the dev host's shj-bot elite.

func fan(origin geom.Pt, facing uint32) combat.Shape {
	return combat.Shape{Kind: combat.ShapeSector, Origin: origin, Facing: facing, Radius: 4000, AngleMdeg: 90_000}
}

func TestRangeRecheckDodgeLeavesTheFan(t *testing.T) {
	o := geom.Pt{X: 50_000, Y: 50_000}
	for _, c := range []struct {
		name   string
		w      combat.Shape
		me     geom.Pt
		move   bool
		maxLen int64 // the step never needs more than this
	}{
		{"straight ahead, close", fan(o, 0), geom.Pt{X: 51_000, Y: 50_000}, true, 1_600},
		{"ahead, off the axis", fan(o, 0), geom.Pt{X: 52_000, Y: 50_700}, true, 2_000},
		{"near the rim: step back out", fan(o, 0), geom.Pt{X: 53_800, Y: 50_000}, true, 800},
		{"facing north", fan(o, 90_000), geom.Pt{X: 50_000, Y: 51_500}, true, 2_200},
		{"already outside (behind)", fan(o, 0), geom.Pt{X: 49_000, Y: 50_000}, false, 0},
		{"already outside (beside)", fan(o, 0), geom.Pt{X: 50_500, Y: 52_000}, false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			to, move := DodgePoint(c.w, c.me, DodgeMarginMM)
			if move != c.move {
				t.Fatalf("move %v, want %v", move, c.move)
			}
			if !move {
				if to != c.me {
					t.Errorf("outside the fan but moves to %v", to)
				}
				return
			}
			if c.w.Contains(to) {
				t.Errorf("destination %v is still inside the fan", to)
			}
			if d := Isqrt(geom.Dist2(to, c.me)); d > c.maxLen {
				t.Errorf("step %d mm, want at most %d", d, c.maxLen)
			}
			if inMargin(c.w, to, DodgeMarginMM/2) {
				t.Errorf("destination %v hugs the edge", to)
			}
		})
	}
}

// inMargin: some point within m of p is inside the shape.
func inMargin(w combat.Shape, p geom.Pt, m int64) bool {
	for _, d := range []geom.Pt{{X: m}, {X: -m}, {Y: m}, {Y: -m}} {
		if w.Contains(geom.Pt{X: p.X + d.X, Y: p.Y + d.Y}) {
			return true
		}
	}
	return false
}

func TestRangeRecheckApproachPoint(t *testing.T) {
	me, tgt := geom.Pt{X: 0, Y: 0}, geom.Pt{X: 10_000, Y: 0}
	if p := ApproachPoint(me, tgt, 1_500); p != (geom.Pt{X: 8_500, Y: 0}) {
		t.Errorf("approach %v, want 1.5 m short of the target", p)
	}
	if p := ApproachPoint(geom.Pt{X: 9_000, Y: 0}, tgt, 1_500); p != (geom.Pt{X: 9_000, Y: 0}) {
		t.Errorf("already within range: stays, got %v", p)
	}
}

func TestRangeRecheckNextSkill(t *testing.T) {
	bar := []string{"s1", "s2", "s3"}
	ready := map[string]int64{"s1": 5_000, "s2": 900}
	if got := NextSkill(bar, ready, nil, 1_000); got != "s2" {
		t.Errorf("first ready in bar order: %s, want s2", got)
	}
	if got := NextSkill(bar, ready, map[string]int64{"s2": 1_200}, 1_000); got != "s3" {
		t.Errorf("s2 held back after a refusal: %s, want s3", got)
	}
	if got := NextSkill(bar, map[string]int64{"s1": 9e3, "s2": 9e3, "s3": 9e3}, nil, 1_000); got != "" {
		t.Errorf("nothing ready: %q, want the basic attack (empty)", got)
	}
}

func TestRangeRecheckMedian(t *testing.T) {
	for _, c := range []struct {
		in   []int64
		want int64
	}{
		{nil, 0},
		{[]int64{7}, 7},
		{[]int64{30, 10, 20}, 20},
		{[]int64{19_600, 20_400, 19_600, 20_400}, 20_000}, // mean of the middle two (A10's median)
		{[]int64{4, 1, 3, 2}, 2},                          // floored
	} {
		in := append([]int64(nil), c.in...)
		if got := MedianMs(c.in); got != c.want {
			t.Errorf("median %v = %d, want %d", c.in, got, c.want)
		}
		for i := range in {
			if in[i] != c.in[i] {
				t.Fatalf("median reordered its input %v", c.in)
			}
		}
	}
}

func TestAngleTo(t *testing.T) {
	o := geom.Pt{}
	for _, c := range []struct {
		to   geom.Pt
		want uint32
	}{
		{geom.Pt{X: 1000}, 0},
		{geom.Pt{Y: 1000}, 90_000},
		{geom.Pt{X: -1000}, 180_000},
		{geom.Pt{Y: -1000}, 270_000},
	} {
		if got := AngleTo(o, c.to); got != c.want {
			t.Errorf("AngleTo %v = %d, want %d", c.to, got, c.want)
		}
	}
}

func TestShapeOfReadsTheWarning(t *testing.T) {
	w := &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_SECTOR, Origin: &pb.Vec2{XMm: 1, YMm: 2},
		Facing: &pb.Direction{AngleMdeg: 45_000}, RadiusMm: 4000, AngleMdeg: 90_000}
	got := ShapeOf(w)
	want := combat.Shape{Kind: combat.ShapeSector, Origin: geom.Pt{X: 1, Y: 2}, Facing: 45_000, Radius: 4000, AngleMdeg: 90_000}
	if got != want {
		t.Errorf("ShapeOf = %+v, want %+v", got, want)
	}
}
