package combattest

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// script is a short swordsman fight on a dummy: the basic attack, 斩风 and
// 断岳 (qmj_s1, 650 ms windup) with time between.
func script(f Fixture) (me, dummy api.EntityID) {
	me = f.Caster(CasterSpec{Class: "qmj", Node: 5, Skills: []api.SkillID{"qmj_a1", "qmj_s1"}})
	dummy = f.Dummy(DummySpec{HPMax: 1_000_000, At: api.Vec2{X: 2000}})
	f.Cast(me, "qmj_a0", Aim{Target: dummy})
	f.Advance(500)
	f.Cast(me, "qmj_a1", Aim{Facing: 0})
	f.Advance(500)
	f.Cast(me, "qmj_s1", Aim{Target: dummy})
	f.Advance(1000)
	return me, dummy
}

// The same script and seed give the same event stream and hits, entry for
// entry; another seed changes the draws.
func TestReplayIdentical(t *testing.T) {
	run := func(seed uint64) ([]Event, []Hit) {
		f := New(t, Options{Seed: seed})
		script(f)
		return f.Events(), f.Hits()
	}
	ev1, h1 := run(7)
	ev2, h2 := run(7)
	if len(h1) < 3 || len(ev1) < len(h1) {
		t.Fatalf("script settled %d hits, %d events", len(h1), len(ev1))
	}
	if !slices.Equal(ev1, ev2) {
		t.Fatalf("event streams differ:\n%v\n%v", ev1, ev2)
	}
	for i := range h1 {
		if h1[i].At != h2[i].At || h1[i].Report.Applied.HPDamage != h2[i].Report.Applied.HPDamage ||
			h1[i].Report.Hit.AttackSample != h2[i].Report.Hit.AttackSample {
			t.Fatalf("hit %d differs: %+v / %+v", i, h1[i], h2[i])
		}
	}
	_, h3 := run(8)
	same := len(h3) == len(h1)
	for i := 0; same && i < len(h1); i++ {
		same = h1[i].Report.Hit.AttackSample == h3[i].Report.Hit.AttackSample
	}
	if same {
		t.Fatal("seed 8 drew exactly what seed 7 drew")
	}
}

// The fixture settles exactly like the real map loop (zone.Zone driving the
// same scene): same targets, same damage, same crits.
func TestFixtureMatchesLoop(t *testing.T) {
	f := New(t, Options{Seed: 3})
	script(f)
	l := newLoop(t, Options{Seed: 3})
	script(l)
	a, b := f.Hits(), l.Hits()
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("fixture %d hits, loop %d", len(a), len(b))
	}
	for i := range a {
		x, y := a[i].Report, b[i].Report
		if x.Target != y.Target || x.Applied.HPDamage != y.Applied.HPDamage || x.Hit.Critical != y.Hit.Critical || a[i].Ref != b[i].Ref {
			t.Fatalf("hit %d: fixture %+v, loop %+v", i, x, y)
		}
	}
}

// A whole skill test in a few lines: 斩风 hits the dummy in its sector, the
// damage equals the formula library's recomputation, the cooldown and the
// mana are the configured ones.
func TestSkillInFewLines(t *testing.T) {
	f := New(t, Options{})
	me := f.Caster(CasterSpec{Class: "qmj", Node: 3, Skills: []api.SkillID{"qmj_a1"}})
	dummy := f.Dummy(DummySpec{At: api.Vec2{X: 2000}, Defense: 60})
	mp := f.MP(me)
	f.Cast(me, "qmj_a1", Aim{Facing: 0})
	f.Advance(250)
	if len(f.Hits()) != 1 || f.Hits()[0].Report.Target != dummy {
		t.Fatalf("hits %+v", f.Hits())
	}
	f.AssertFormula(f.Hits()[0])
	if f.MP(me) != mp-6 || f.CooldownEnd(me, "qmj_a1") != f.Now()+5000 {
		t.Fatalf("mp %d→%d, cooldown end %d at %d", mp, f.MP(me), f.CooldownEnd(me, "qmj_a1"), f.Now())
	}
	f.AssertPosition(me, api.Vec2{}, 0)
}

// recTB records a fixture failure instead of stopping the test.
type recTB struct {
	testing.TB
	failed bool
}

func (r *recTB) Fatalf(string, ...any) { r.failed = true }
func (r *recTB) Helper()               {}

// AssertFormula catches a settlement that differs from the formula
// library's recomputation.
func TestAssertFormulaCatchesDrift(t *testing.T) {
	rec := &recTB{TB: t}
	f := New(rec, Options{})
	me := f.Caster(CasterSpec{Class: "qmj", Node: 3})
	dummy := f.Dummy(DummySpec{At: api.Vec2{X: 1000}})
	f.Cast(me, "qmj_a0", Aim{Target: dummy})
	f.Advance(100) // the basic attack's windup (DEC-2026-148⑥)
	if len(f.Hits()) == 0 {
		t.Fatal("basic attack did not hit by its commit point")
	}
	h := f.Hits()[0]
	f.AssertFormula(h)
	if rec.failed {
		t.Fatal("a faithful hit failed the formula check")
	}
	h.Report.Hit.Final++
	f.AssertFormula(h)
	if !rec.failed {
		t.Fatal("a drifted hit passed the formula check")
	}
}

// Dummies: HP and defense are set, a plain one neither moves nor strikes;
// one that fights back attacks the caster near it, one that moves walks.
func TestDummyOptions(t *testing.T) {
	f := New(t, Options{})
	me := f.Caster(CasterSpec{Class: "qmj", Node: 3})
	still := f.Dummy(DummySpec{HPMax: 5000, At: api.Vec2{X: 1500}})
	if f.HP(still) != 5000 {
		t.Fatalf("dummy HP %d", f.HP(still))
	}
	hp := f.HP(me)
	f.Advance(5000)
	if f.HP(me) != hp || f.Position(still) != (api.Vec2{X: 1500}) {
		t.Fatal("a plain dummy acted")
	}
	g := New(t, Options{})
	me = g.Caster(CasterSpec{Class: "qmj", Node: 3})
	back := g.Dummy(DummySpec{HPMax: 50_000, At: api.Vec2{X: 1500}, FightsBack: true, Moves: true})
	hp = g.HP(me)
	g.Cast(me, "qmj_a0", Aim{Target: back})
	g.Advance(8000)
	if g.HP(me) >= hp {
		t.Fatal("a dummy that fights back never struck")
	}
}

// A saved test-range case runs headless: targets, loadout, script and the
// expectations (formula equality, exact value, status) are checked.
func TestRunCase(t *testing.T) {
	f := New(t, Options{})
	f.RunCase(filepath.Join("testdata", "qmj_zhanfeng_dummy.testcase.yaml"))
	if len(f.Hits()) == 0 {
		t.Fatal("case settled nothing")
	}
}

// A module registered for a skill runs inside the fixture.
func TestFixtureRunsModules(t *testing.T) {
	var hits int
	reg := api.NewRegistry()
	if err := reg.RegisterSkill("probe", countHits{n: &hits}); err != nil {
		t.Fatal(err)
	}
	f := New(t, Options{Registry: reg, Behaviors: map[api.SkillID]api.BehaviorID{"qmj_a1": "probe"}})
	me := f.Caster(CasterSpec{Class: "qmj", Node: 3, Skills: []api.SkillID{"qmj_a1"}})
	f.Dummy(DummySpec{At: api.Vec2{X: 2000}})
	f.Cast(me, "qmj_a1", Aim{})
	f.Advance(300)
	if hits != 1 || len(f.Hits()) != 1 {
		t.Fatalf("module saw %d hits, fixture %d", hits, len(f.Hits()))
	}
}

type countHits struct {
	api.BaseSkill
	n *int
}

func (c countHits) OnHit(ctx api.Context, cs api.Cast, t api.EntityID) error {
	*c.n++
	return c.BaseSkill.OnHit(ctx, cs, t)
}
