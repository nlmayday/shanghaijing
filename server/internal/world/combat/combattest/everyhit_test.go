package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// The dummy comparison's alarm (DEC-2026-143): a skill cast more than once
// that never hit fails AssertEverySkillHits, unless the test names it as a
// legal miss; skills that hit pass.
func TestAssertEverySkillHits(t *testing.T) {
	rec := &recTB{TB: t}
	f := New(rec, Options{})
	a := f
	me := f.Caster(CasterSpec{Class: "qmj", Node: 5, Skills: []api.SkillID{"qmj_a1"}})
	dummy := f.Dummy(DummySpec{HPMax: 1_000_000, At: api.Vec2{X: 2000}})
	f.Cast(me, "qmj_a0", Aim{Target: dummy})
	f.Advance(500)
	a.AssertEverySkillHits()
	if rec.failed {
		t.Fatal("a skill that hit raised the alarm")
	}
	f.Cast(me, "qmj_a1", Aim{Facing: 180_000}) // away from the dummy
	f.Advance(1000)
	a.AssertEverySkillHits("qmj_a1")
	if rec.failed {
		t.Fatal("a legal miss named by the test raised the alarm")
	}
	a.AssertEverySkillHits()
	if !rec.failed {
		t.Fatal("a skill cast without a single hit passed")
	}
}
