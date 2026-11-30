package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Each shape: inside, on the boundary (inside) and outside (P1-A10).
func TestShapeContains(t *testing.T) {
	o := geom.Pt{X: 10_000, Y: 10_000}
	at := func(dx, dy int64) geom.Pt { return geom.Pt{X: o.X + dx, Y: o.Y + dy} }
	cases := []struct {
		name string
		s    Shape
		p    geom.Pt
		want bool
	}{
		{"single inside", Shape{Kind: ShapeSingle, Origin: o, Radius: 2200}, at(2199, 0), true},
		{"single edge", Shape{Kind: ShapeSingle, Origin: o, Radius: 2200}, at(0, -2200), true},
		{"single outside", Shape{Kind: ShapeSingle, Origin: o, Radius: 2200}, at(2201, 0), false},
		{"single unlimited", Shape{Kind: ShapeSingle, Origin: o}, at(90_000, 0), true},
		{"circle inside", Shape{Kind: ShapeCircle, Origin: o, Radius: 3000}, at(-2000, 2000), true},
		{"circle edge", Shape{Kind: ShapeCircle, Origin: o, Radius: 3000}, at(0, 3000), true},
		{"circle outside", Shape{Kind: ShapeCircle, Origin: o, Radius: 3000}, at(2122, 2122), false},
		{"sector inside", Shape{Kind: ShapeSector, Origin: o, Radius: 2500, AngleMdeg: 90_000}, at(2000, 300), true},
		{"sector edge ray", Shape{Kind: ShapeSector, Origin: o, Radius: 2500, AngleMdeg: 90_000}, at(1000, 1000), true},
		{"sector arc", Shape{Kind: ShapeSector, Origin: o, Radius: 2500, AngleMdeg: 90_000}, at(2000, -1500), true},
		{"sector beside", Shape{Kind: ShapeSector, Origin: o, Radius: 2500, AngleMdeg: 90_000}, at(1000, 1100), false},
		{"sector beyond", Shape{Kind: ShapeSector, Origin: o, Radius: 2500, AngleMdeg: 90_000}, at(2501, 0), false},
		{"sector behind", Shape{Kind: ShapeSector, Origin: o, Radius: 2500, AngleMdeg: 90_000}, at(-1000, 0), false},
		{"sector apex", Shape{Kind: ShapeSector, Origin: o, Radius: 2500, AngleMdeg: 90_000}, o, true},
		{"sector north", Shape{Kind: ShapeSector, Origin: o, Facing: 90_000, Radius: 2500, AngleMdeg: 90_000}, at(0, 2000), true},
		{"sector north misses east", Shape{Kind: ShapeSector, Origin: o, Facing: 90_000, Radius: 2500, AngleMdeg: 90_000}, at(2000, 0), false},
		{"sector across zero", Shape{Kind: ShapeSector, Origin: o, Facing: 350_000, Radius: 2500, AngleMdeg: 40_000}, at(2000, 300), true},
		{"rect inside", Shape{Kind: ShapeRect, Origin: o, Length: 4000, Width: 2000}, at(2000, 500), true},
		{"rect corner", Shape{Kind: ShapeRect, Origin: o, Length: 4000, Width: 2000}, at(4000, -1000), true},
		{"rect short edge", Shape{Kind: ShapeRect, Origin: o, Length: 4000, Width: 2000}, at(0, 1000), true},
		{"rect beyond", Shape{Kind: ShapeRect, Origin: o, Length: 4000, Width: 2000}, at(4001, 0), false},
		{"rect behind", Shape{Kind: ShapeRect, Origin: o, Length: 4000, Width: 2000}, at(-1, 0), false},
		{"rect wide", Shape{Kind: ShapeRect, Origin: o, Length: 4000, Width: 2000}, at(2000, 1001), false},
		{"rect north", Shape{Kind: ShapeRect, Origin: o, Facing: 90_000, Length: 4000, Width: 2000}, at(-1000, 4000), true},
		{"unknown", Shape{Kind: "NONE", Origin: o, Radius: 3000}, o, false},
	}
	for _, tc := range cases {
		if got := tc.s.Contains(tc.p); got != tc.want {
			t.Errorf("%s: Contains(%v) = %v, want %v", tc.name, tc.p, got, tc.want)
		}
	}
}
