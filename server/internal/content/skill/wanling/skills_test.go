package wanling_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// 灵兽扑袭 (04 §8.2 WLY-A1): the beast spirit is presentation only. The
// cast reaches a target within range_m (4 m; beyond it is refused, see
// TestSkillContracts), settles one hit whose source is the tamer, and puts
// no attackable entity into the world: the next entity placed takes the
// very next ID.
func TestPounceNoSpiritEntity(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualQi, 0, "wly_a1")
	d := dummy(f, east(configRow(t, "wly_a1").mm(t, "range_m")))
	castAt(t, f, me, "wly_a1", combattest.Aim{Target: d})
	f.Advance(tick(t))
	if n := len(hitsBy(f, me, "wly_a1")); n != 1 {
		t.Fatalf("%d hits by 灵兽扑袭, want 1", n)
	}
	for _, h := range f.Hits() {
		if h.Source != me || h.Report.Target != d {
			t.Fatalf("hit %+v: not the tamer on the dummy", h)
		}
	}
	if next := dummy(f, north(3000)); next != d+1 {
		t.Fatalf("next entity %d after dummy %d: the cast spawned an entity", next, d)
	}
}

// 缚灵术 (04 §8.2 WLY-A2; 05 §7.0.1, §7.1): the ground circle roots the
// enemies inside its radius, none outside; roots diminish in their own
// group (a second root within the reset lasts step_2 of the base); a root
// never interrupts the target's windup (interrupt_power 0): a fighting
// dummy rooted at any moment of its attack cycle strikes exactly when it
// would have unrooted.
func TestRootGround(t *testing.T) {
	base := configRow(t, "wly_a2_root").ms(t, "duration_ms")
	radius := configRow(t, "wly_a2").mm(t, "radius")
	f := fixture(t, nil)
	a := caster(f, manualFeng, 0, "wly_a2")
	b := f.Caster(combattest.CasterSpec{Class: class, Manual: manualFeng, Skills: []api.SkillID{"wly_a2"}, At: north(1000)})
	in := dummy(f, east(4000))
	out := dummy(f, east(4000+radius+1000))
	castAt(t, f, a, "wly_a2", combattest.Aim{Point: east(4000)})
	if f.Stacks(in, statusRoot) != 1 || f.Stacks(out, statusRoot) != 0 {
		t.Fatalf("root inside %d, outside %d; want 1 and 0", f.Stacks(in, statusRoot), f.Stacks(out, statusRoot))
	}
	expireAfter(t, f, in, statusRoot, base)
	step2 := num.Millis(param(t, "combat/params/COMBAT-COMBAT-RULES-V1.yaml", "control_dr.step_2"))
	castAt(t, f, b, "wly_a2", combattest.Aim{Point: east(4000)})
	expireAfter(t, f, in, statusRoot, base*step2/10_000)
}

// expireAfter: s on e lasts d from now (one tick of slack before).
func expireAfter(t *testing.T, f combattest.Fixture, e api.EntityID, s api.StatusID, d num.Millis) {
	t.Helper()
	f.Advance(d - tick(t))
	if f.Stacks(e, s) == 0 {
		t.Fatalf("%s ended before %d ms", s, d)
	}
	f.Advance(tick(t))
	if f.Stacks(e, s) != 0 {
		t.Fatalf("%s outlived %d ms", s, d)
	}
}

func TestRootDoesNotInterrupt(t *testing.T) {
	cycle := configRow(t, "n01_bite").ms(t, "windup_ms") * 4
	for off := num.Millis(0); off < cycle; off += tick(t) {
		baseline := biteTimes(t, false, off)
		if len(baseline) == 0 {
			t.Fatal("the dummy never struck")
		}
		if got := biteTimes(t, true, off); !slices.Equal(got, baseline) {
			t.Fatalf("rooted %d ms into the cycle: strikes %v, unrooted %v", off, got, baseline)
		}
	}
}

// biteTimes engages a fighting dummy, waits off and casts 缚灵术 on it:
// with root set the real skill (damage and root), else a test module
// settling only the same row's damage. It returns when the dummy's strikes
// landed over the following seconds.
func biteTimes(t *testing.T, root bool, off num.Millis) []num.Millis {
	t.Helper()
	opts := combattest.Options{Registry: registry(t, map[api.BehaviorID]api.SkillBehavior{"test_damage_only": damageOnly{}})}
	if !root {
		opts.Behaviors = map[api.SkillID]api.BehaviorID{"wly_a2": "test_damage_only"}
	}
	f := combattest.New(t, opts)
	me := caster(f, manualFeng, 0, "wly_a2")
	d := f.Dummy(combattest.DummySpec{HPMax: bigHP, FightsBack: true, At: east(1500)})
	basicHit(t, f, me, d)
	f.Advance(off)
	castAt(t, f, me, "wly_a2", combattest.Aim{Point: east(1500)})
	if got := f.Stacks(d, statusRoot); (got == 1) != root {
		t.Fatalf("root on the dummy %d (rooting %v)", got, root)
	}
	f.Advance(3000)
	var at []num.Millis
	for _, h := range hitsBy(f, d, "") {
		at = append(at, h.At)
	}
	return at
}

// damageOnly is a test module: each hit settles the skill row's damage
// alone, without its effects (缚灵术 without the root, the baseline).
type damageOnly struct{ api.BaseSkill }

func (damageOnly) OnHit(ctx api.Context, c api.Cast, tg api.EntityID) error {
	_, err := ctx.Damage(api.DamageSpec{Target: tg, From: api.SettleRef{Skill: c.Skill}})
	return err
}

// 御风步 (04 §8.2 WLY-A3; 05 §10.3; SEC-003 as DEC-2026-141② restates
// it): a dash of displacement_m in the aimed direction that never passes a
// wall nor ends where it cannot stand; it cannot be cast while rooted
// (refused, nothing spent).
func TestWindStepSEC003(t *testing.T) {
	dashSEC003(t, "wly_a3", class, manualFeng)
}

func TestWindStepRootedRefused(t *testing.T) {
	rec := &refusals{TB: t}
	f := combattest.New(rec, combattest.Options{Registry: registry(t, map[api.BehaviorID]api.SkillBehavior{"test_self_root": selfApply{"wly_a2_root"}}),
		Behaviors: map[api.SkillID]api.BehaviorID{"wly_q1": "test_self_root"}})
	me := caster(f, manualFeng, 0, "wly_a3", "wly_q1")
	d := dummy(f, east(3000))
	castAt(t, f, me, "wly_q1", combattest.Aim{Target: d})
	if f.Stacks(me, statusRoot) != 1 {
		t.Fatal("test setup: the tamer is not rooted")
	}
	mp := f.MP(me)
	f.Cast(me, "wly_a3", combattest.Aim{Facing: 0})
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "CONDITION_UNMET") {
		t.Fatalf("御风步 while rooted: %v", rec.msgs)
	}
	if f.MP(me) != mp || f.CooldownEnd(me, "wly_a3") != 0 || f.Position(me) != origin {
		t.Fatalf("refused cast spent: mp %d→%d, cooldown %d, at %+v", mp, f.MP(me), f.CooldownEnd(me, "wly_a3"), f.Position(me))
	}
}

// selfApply is a test module: on commit the caster applies row to itself
// (a root on the tamer, which no enemy in the arena can give).
type selfApply struct{ row api.EffectID }

func (selfApply) Validate(api.Context, api.Cast) error { return nil }
func (s selfApply) OnCommit(ctx api.Context, _ api.Cast) error {
	return ctx.ApplyEffect(api.EffectSpec{Target: ctx.Self(), Effect: s.row})
}
func (selfApply) OnHit(api.Context, api.Cast, api.EntityID) error { return nil }
func (selfApply) OnTick(api.Context, api.Cast, int) error         { return nil }
func (selfApply) OnEnd(api.Context, api.Cast, api.CastOutcome)    {}

// targetApply is a test module: each hit applies row to the target (a
// normal cleanse on the dummy).
type targetApply struct{ row api.EffectID }

func (targetApply) Validate(api.Context, api.Cast) error { return nil }
func (targetApply) OnCommit(api.Context, api.Cast) error { return nil }
func (s targetApply) OnHit(ctx api.Context, _ api.Cast, tg api.EntityID) error {
	return ctx.ApplyEffect(api.EffectSpec{Target: tg, Effect: s.row})
}
func (targetApply) OnTick(api.Context, api.Cast, int) error      { return nil }
func (targetApply) OnEnd(api.Context, api.Cast, api.CastOutcome) {}

// 兽印追猎 (04 §8.2 WLY-Q1; 05 §7.0.1 MARK): the hit marks the target for
// its row's duration; a normal cleanse removes it; when the marked target
// dies the mark goes with it and no other enemy gets it.
func TestHuntMark(t *testing.T) {
	dur := configRow(t, "wly_q1_mark").ms(t, "duration_ms")
	f := fixture(t, nil)
	me := caster(f, manualQi, 0, "wly_q1")
	d := dummy(f, east(3000))
	castAt(t, f, me, "wly_q1", combattest.Aim{Target: d})
	expireAfter(t, f, d, statusMark, dur)

	g := combattest.New(t, combattest.Options{Registry: registry(t, map[api.BehaviorID]api.SkillBehavior{"test_cleanse": targetApply{"bcd_a2_cleanse"}}),
		Behaviors: map[api.SkillID]api.BehaviorID{"wly_a1": "test_cleanse"}})
	me2 := caster(g, manualQi, 0, "wly_q1", "wly_a1")
	d2 := dummy(g, east(3000))
	castAt(t, g, me2, "wly_q1", combattest.Aim{Target: d2})
	castAt(t, g, me2, "wly_a1", combattest.Aim{Target: d2})
	if g.Stacks(d2, statusMark) != 0 {
		t.Fatal("a normal cleanse left 兽印")
	}

	h := fixture(t, nil)
	me3 := caster(h, manualQi, 0, "wly_q1")
	weak := h.Dummy(combattest.DummySpec{HPMax: 1, At: east(3000)})
	other := dummy(h, east(3500))
	castAt(t, h, me3, "wly_q1", combattest.Aim{Target: weak})
	h.Advance(tick(t))
	if h.Stacks(weak, statusMark) != 0 || h.Stacks(other, statusMark) != 0 {
		t.Fatalf("after the kill: mark on the dead %d, on the other %d", h.Stacks(weak, statusMark), h.Stacks(other, statusMark))
	}
}

// 风缚场 (04 §8.2 WLY-F1): the ground area ticks its field row one
// interval after the commit and every interval while it lasts, and slows
// the enemies inside; two tamers' fields on one target keep one slow (the
// highest, 05 §7.0.1: 同组取最高), never stacked.
func TestWindField(t *testing.T) {
	field := configRow(t, "wly_f1_field")
	every, dur := field.ms(t, "tick_interval_ms"), field.ms(t, "duration_ms")
	f := fixture(t, nil)
	a := caster(f, manualFeng, 0, "wly_f1")
	b := f.Caster(combattest.CasterSpec{Class: class, Manual: manualFeng, Skills: []api.SkillID{"wly_f1"}, At: north(1000)})
	d := dummy(f, east(5000))
	castAt(t, f, a, "wly_f1", combattest.Aim{Point: east(5000)})
	commit := f.Now()
	f.Advance(tick(t)) // the aura is held from the area pass after the commit
	if f.Stacks(d, statusSlow) != 1 {
		t.Fatal("no slow inside the field")
	}
	castAt(t, f, b, "wly_f1", combattest.Aim{Point: east(5000)})
	f.Advance(tick(t))
	if n := f.Stacks(d, statusSlow); n != 1 {
		t.Fatalf("two fields: %d slows, want the highest one", n)
	}
	f.Advance(commit + dur - f.Now())
	var at []num.Millis
	for _, h := range hitsBy(f, a, "") {
		at = append(at, h.At)
		if coefOf(t, h) != field.i64(t, "coefficient_fp") {
			t.Fatalf("tick coefficient %d, field row %d", coefOf(t, h), field.i64(t, "coefficient_fp"))
		}
	}
	var want []num.Millis
	for k := num.Millis(1); k*every <= dur; k++ {
		want = append(want, commit+k*every)
	}
	if !slices.Equal(at, want) {
		t.Fatalf("field ticks at %v, want %v", at, want)
	}
}
