package qingming_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

func box(x0, y0, x1, y1 num.Millimetres) []api.Vec2 {
	return []api.Vec2{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

// 御剑突进 (DASH) is displaced by the kernel at its commit point (DEC-2026-140②,
// 141): it never passes a wall and never ends where it cannot stand
// (SEC-003 as DEC-2026-141② restates it: stop before the wall, walk back
// from an unstandable end, stay put only when nothing is standable), and it
// moves at most displacement_m.
func TestYujianDashSEC003(t *testing.T) {
	dist := configRow(t, "qmj_a2").mm(t, "displacement_m")
	wallX := origin.X + dist/2
	pitX := origin.X + dist - 500
	cases := []struct {
		name    string
		terrain *combattest.Terrain
		check   func(t *testing.T, end api.Vec2)
	}{
		{"open ground", nil, func(t *testing.T, end api.Vec2) {
			if end != east(dist) {
				t.Fatalf("ended at %+v, want %+v", end, east(dist))
			}
		}},
		{"wall across the path", &combattest.Terrain{Walls: [][]api.Vec2{box(wallX, origin.Y-5000, wallX+500, origin.Y+5000)}},
			func(t *testing.T, end api.Vec2) {
				if end.X >= wallX || end.X <= origin.X || end.Y != origin.Y {
					t.Fatalf("ended at %+v: not before the wall at x=%d", end, wallX)
				}
			}},
		{"unstandable end", &combattest.Terrain{NoStand: [][]api.Vec2{box(pitX, origin.Y-1000, pitX+2000, origin.Y+1000)}},
			func(t *testing.T, end api.Vec2) {
				if end.X >= pitX || end.X <= origin.X {
					t.Fatalf("ended at %+v: not walked back out of the pit at x=%d", end, pitX)
				}
			}},
		{"nothing standable", &combattest.Terrain{NoStand: [][]api.Vec2{box(origin.X+1, origin.Y-1000, origin.X+dist+1000, origin.Y+1000)}},
			func(t *testing.T, end api.Vec2) {
				if end != origin {
					t.Fatalf("moved to %+v with no standable point on the line", end)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(t, tc.terrain)
			me := caster(f, manualSha, "qmj_a2")
			castAt(t, f, me, "qmj_a2", combattest.Aim{Facing: 0})
			end := f.Position(me)
			if end.X-origin.X > dist {
				t.Fatalf("moved %d, displacement_m %d", end.X-origin.X, dist)
			}
			tc.check(t, end)
			if f.CooldownEnd(me, "qmj_a2") == 0 {
				t.Fatal("the cast did not settle (no cooldown)")
			}
		})
	}
}

// 御剑突进 acts at the real positions (DEC-2026-091): toward a far dummy it
// closes exactly the distance it moved; toward a near one it stops one body
// radius short of it (DEC-2026-141①) and hits it.
func TestYujianDashPositions(t *testing.T) {
	dist := configRow(t, "qmj_a2").mm(t, "displacement_m")
	f := fixture(t, nil)
	me := caster(f, manualSha, "qmj_a2")
	far := dummy(f, east(dist+4000))
	castAt(t, f, me, "qmj_a2", combattest.Aim{Facing: 0})
	moved := f.Position(me).X - origin.X
	if got, want := f.Position(far).X-f.Position(me).X, dist+4000-moved; got != want || moved != dist {
		t.Fatalf("moved %d; distance to the dummy %d, want %d", moved, got, want)
	}

	g := fixture(t, nil)
	me2 := caster(g, manualSha, "qmj_a2")
	near := dummy(g, east(3000))
	castAt(t, g, me2, "qmj_a2", combattest.Aim{Facing: 0})
	gap := g.Position(near).X - g.Position(me2).X
	if gap <= 0 || gap >= 3000 {
		t.Fatalf("stopped %d from the near dummy", gap)
	}
	if len(hitsBy(g, me2, "qmj_a2")) != 1 {
		t.Fatal("御剑突进 did not hit the dummy it stopped at")
	}
}

// 御剑突进's shield never absorbs more than its share of max HP (the
// single-shield cap, 05 §6.2) and its super armour lasts its row's
// duration (05 §7.0.1).
func TestYujianShieldAndSuperArmor(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualSha, "qmj_a2")
	hpMax := f.HP(me)
	mob := f.Dummy(combattest.DummySpec{HPMax: bigHP, FightsBack: true, At: east(1500)})
	basicHit(t, f, me, mob) // the dummy fights back from now on
	castAt(t, f, me, "qmj_a2", combattest.Aim{Facing: 0})
	committed := f.Now()
	armor := configRow(t, "qmj_a2_super_armor").ms(t, "duration_ms")
	if f.Stacks(me, "super_armor") != 1 {
		t.Fatal("no super armour after the commit")
	}
	f.Advance(armor - tick(t))
	if f.Stacks(me, "super_armor") != 1 {
		t.Fatal("super armour ended early")
	}
	f.Advance(tick(t))
	if f.Stacks(me, "super_armor") != 0 {
		t.Fatal("super armour outlived its duration")
	}
	shield := configRow(t, "qmj_a2_shield")
	f.Advance(committed + shield.ms(t, "duration_ms") - f.Now())
	capped := hpMax * shield.i64(t, "max_hp_ratio_bps") / 10_000
	var absorbed int64
	for _, h := range f.Hits() {
		if h.Report.Target == me {
			absorbed += h.Report.Applied.Shielded
		}
	}
	if absorbed > capped {
		t.Fatalf("shield absorbed %d, cap %d", absorbed, capped)
	}
	if len(applied(f, me, "qmj_a2_shield")) != 1 {
		t.Fatal("no combat.effect.applied for the shield")
	}
}
