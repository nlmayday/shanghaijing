package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

func mm(v int64) num.Millimetres { return num.Millimetres(v) }

func box(x0, y0, x1, y1 int64) []api.Vec2 {
	return []api.Vec2{{X: mm(x0), Y: mm(y0)}, {X: mm(x1), Y: mm(y0)}, {X: mm(x1), Y: mm(y1)}, {X: mm(x0), Y: mm(y1)}}
}

// SEC-003 can be built in a content test. 御剑冲 declares DASH, so the
// kernel displaces it (DEC-2026-141②; no module call): on open ground it
// moves the configured 6 m, a wall across the path stops it at the last
// standable point before the wall, an unstandable end walks back along the
// line to the nearest standable point (SEC-003 as DEC-2026-141 restates
// it); it never passes a wall or ends where it cannot stand.
func TestTerrainBlocksDisplacement(t *testing.T) {
	start := api.Vec2{X: 10_000, Y: 10_000}
	cases := []struct {
		name    string
		terrain *Terrain
		want    api.Vec2
	}{
		{"open ground", nil, api.Vec2{X: 16_000, Y: 10_000}},
		{"wall across the path", &Terrain{Walls: [][]api.Vec2{box(12_000, 5_000, 12_500, 15_000)}}, api.Vec2{X: 11_900, Y: 10_000}},
		{"unstandable end", &Terrain{NoStand: [][]api.Vec2{box(15_000, 9_000, 17_000, 11_000)}}, api.Vec2{X: 14_900, Y: 10_000}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := New(t, Options{Terrain: tc.terrain})
			me := f.Caster(CasterSpec{Class: "qmj", Node: 5, Skills: []api.SkillID{"qmj_a2"}, At: start})
			f.Cast(me, "qmj_a2", Aim{Facing: 0})
			f.Advance(1000)
			f.AssertPosition(me, tc.want, 0)
		})
	}
}
