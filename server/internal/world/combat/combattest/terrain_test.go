package combattest

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// dash is a behaviour whose commit dashes the caster 10 m east (御剑冲
// clamps it to its displacement) and keeps the kernel's answer.
type dash struct {
	api.BaseSkill
	err *error
}

func (d dash) OnCommit(ctx api.Context, c api.Cast) error {
	from, _ := ctx.Position(c.Caster)
	_, *d.err = ctx.Displace(api.DisplaceSpec{Mover: c.Caster, Toward: api.Vec2{X: from.X + 10_000, Y: from.Y}})
	return nil
}

func mm(v int64) num.Millimetres { return num.Millimetres(v) }

func box(x0, y0, x1, y1 int64) []api.Vec2 {
	return []api.Vec2{{X: mm(x0), Y: mm(y0)}, {X: mm(x1), Y: mm(y0)}, {X: mm(x1), Y: mm(y1)}, {X: mm(x0), Y: mm(y1)}}
}

// SEC-003 can be built in a content test: a wall across the dash path or
// an unstandable end makes the displacement fail with nothing moved; on
// open ground it moves the configured 6 m.
func TestTerrainBlocksDisplacement(t *testing.T) {
	start := api.Vec2{X: 10_000, Y: 10_000}
	cases := []struct {
		name    string
		terrain *Terrain
		wantX   api.Vec2
		blocked bool
	}{
		{"open ground", nil, api.Vec2{X: 16_000, Y: 10_000}, false},
		{"wall across the path", &Terrain{Walls: [][]api.Vec2{box(12_000, 5_000, 12_500, 15_000)}}, start, true},
		{"unstandable end", &Terrain{NoStand: [][]api.Vec2{box(15_000, 9_000, 17_000, 11_000)}}, start, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			reg := api.NewRegistry()
			if e := reg.RegisterSkill("dash", dash{err: &err}); e != nil {
				t.Fatal(e)
			}
			f := New(t, Options{Registry: reg, Behaviors: map[api.SkillID]api.BehaviorID{"qmj_a2": "dash"}, Terrain: tc.terrain})
			me := f.Caster(CasterSpec{Class: "qmj", Node: 5, Skills: []api.SkillID{"qmj_a2"}, At: start})
			f.Cast(me, "qmj_a2", Aim{Facing: 0})
			f.Advance(1000)
			if got := errors.Is(err, api.ErrDestinationBlocked); got != tc.blocked {
				t.Fatalf("blocked %v (%v), want %v", got, err, tc.blocked)
			}
			f.AssertPosition(me, tc.wantX, 0)
		})
	}
}
