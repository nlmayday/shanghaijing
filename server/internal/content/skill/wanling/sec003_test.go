package wanling_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

func box(x0, y0, x1, y1 num.Millimetres) []api.Vec2 {
	return []api.Vec2{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

// dashSEC003 checks a kernel DASH skill against SEC-003 as DEC-2026-141②
// restates it: at most displacement_m on open ground, stopped before a
// wall across the path, walked back out of an unstandable end, left in
// place only when nothing on the line is standable; the cast settles
// (its cooldown runs) in every case.
func dashSEC003(t *testing.T, skill api.SkillID, cls, manual string) {
	t.Helper()
	dist := configRow(t, string(skill)).mm(t, "displacement_m")
	wallX, pitX := origin.X+dist/2, origin.X+dist-500
	cases := []struct {
		name    string
		terrain *combattest.Terrain
		ok      func(end api.Vec2) bool
	}{
		{"open ground", nil, func(end api.Vec2) bool { return end == api.Vec2{X: origin.X + dist, Y: origin.Y} }},
		{"wall across the path", &combattest.Terrain{Walls: [][]api.Vec2{box(wallX, origin.Y-5000, wallX+500, origin.Y+5000)}},
			func(end api.Vec2) bool { return end.X < wallX && end.X > origin.X && end.Y == origin.Y }},
		{"unstandable end", &combattest.Terrain{NoStand: [][]api.Vec2{box(pitX, origin.Y-1000, pitX+2000, origin.Y+1000)}},
			func(end api.Vec2) bool { return end.X < pitX && end.X > origin.X }},
		{"nothing standable", &combattest.Terrain{NoStand: [][]api.Vec2{box(origin.X+1, origin.Y-1000, origin.X+dist+1000, origin.Y+1000)}},
			func(end api.Vec2) bool { return end == origin }},
	}
	for _, tc := range cases {
		t.Run(string(skill)+"/"+tc.name, func(t *testing.T) {
			f := combattest.New(t, combattest.Options{Registry: registry(t, nil), Terrain: tc.terrain})
			me := f.Caster(combattest.CasterSpec{Class: cls, Manual: manual, Skills: []api.SkillID{skill}, At: origin})
			castAt(t, f, me, skill, combattest.Aim{Facing: 0})
			end := f.Position(me)
			if end.X-origin.X > dist || !tc.ok(end) {
				t.Fatalf("ended at %+v (displacement_m %d)", end, dist)
			}
			if f.CooldownEnd(me, skill) == 0 {
				t.Fatal("the cast did not settle (no cooldown)")
			}
		})
	}
}

// 破阵冲 (zyw_a3, a kernel DASH) passes SEC-003 too (P2-F04 完成标准).
func TestBreakthroughChargeSEC003(t *testing.T) {
	dashSEC003(t, "zyw_a3", "zyw", "zyw_jin")
}

// 乘风返影 (wly_f2, 04 §8.2; SEC-003): the second stage returns the tamer
// to the recorded point within range_m along a clear line; with a wall
// between, or beyond range_m, the return fails, the tamer stays and the
// cooldown still runs from the second stage.
func TestReturnShadowSEC003(t *testing.T) {
	back := configRow(t, "wly_f2").mm(t, "range_m")
	wallX := origin.X + 1500
	wall := &combattest.Terrain{Walls: [][]api.Vec2{box(wallX, origin.Y-5000, wallX+300, origin.Y+5000)}}
	cases := []struct {
		name    string
		terrain *combattest.Terrain
		to      api.Vec2
		returns bool
	}{
		{"clear and near", nil, east(3000), true},
		{"wall between", wall, east(3000), false},
		{"beyond range_m", nil, east(back + 100), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := combattest.New(t, combattest.Options{Registry: registry(t, nil), Terrain: tc.terrain})
			me := caster(f, manualFeng, 0, "wly_f2")
			castAt(t, f, me, "wly_f2", combattest.Aim{})
			f.Move(me, tc.to)
			f.Cast(me, "wly_f2", combattest.Aim{})
			f.Advance(max(configRow(t, "wly_f2").ms(t, "commit_at_ms"), tick(t)))
			if got := f.Position(me); (got == origin) != tc.returns {
				t.Fatalf("after the second stage at %+v (returns %v)", got, tc.returns)
			}
			if f.CooldownEnd(me, "wly_f2") == 0 {
				t.Fatal("no cooldown after the second stage")
			}
		})
	}
}
