package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// w03FightDeadline bounds one standard-node fight against a W03 normal
// monster. 10 §2 targets 2–6 s (melee), 2–7 s (heavy) for the standard
// build's rotation; a bare basic attack with no gear is slower, so the
// bound only catches an order-of-magnitude error.
const w03FightDeadline num.Millis = 120_000

// basicEvery is how often the test player presses the basic attack: above
// its windup plus recovery (100 + 150 ms) and any attack-speed interval.
const basicEvery num.Millis = 1000

// A node-9 swordsman (金丹 1, the W03 band's lowest node) kills each W03
// normal monster with basic attacks, and the monster fights back with its
// own configured skill (10 §4 N01/N02) through the one damage pipeline.
func TestW03NormalMonstersFightAndDie(t *testing.T) {
	for _, tc := range []struct {
		monster string
		skill   api.SkillID
		at      api.Vec2
	}{
		{"m301", "n02_feather_m301", api.Vec2{X: 1500}},
		{"m302", "n01_punch_m302", api.Vec2{X: 1500}},
		{"m303", "n01_bite_m303", api.Vec2{X: 1500}},
	} {
		t.Run(tc.monster, func(t *testing.T) {
			f := New(t, Options{Seed: 9})
			me := f.Caster(CasterSpec{Class: "qmj", Node: 9})
			mob := f.Monster(tc.monster, tc.at)
			start := f.HP(me)
			for f.Now() < w03FightDeadline && !killed(f, mob) && f.HP(me) > 0 {
				f.Cast(me, "qmj_a0", Aim{Target: mob})
				f.Advance(basicEvery)
			}
			if !killed(f, mob) {
				t.Fatalf("%s still alive after %d ms (player HP %d)", tc.monster, f.Now(), f.HP(me))
			}
			struck := false
			for _, h := range f.Hits() {
				f.AssertFormula(h)
				if h.Source == mob {
					struck = true
				}
			}
			if !struck || f.HP(me) >= start {
				t.Fatalf("%s never struck back with %s (player HP %d → %d)", tc.monster, tc.skill, start, f.HP(me))
			}
			t.Logf("%s died at %d ms; player HP %d → %d", tc.monster, f.Now(), start, f.HP(me))
		})
	}
}

// killed reports whether a hit on id was lethal (the scene removes the
// dead monster, so its HP can no longer be read).
func killed(f Fixture, id api.EntityID) bool {
	for _, h := range f.Hits() {
		if h.Report.Target == id && h.Report.Applied.Lethal {
			return true
		}
	}
	return false
}
