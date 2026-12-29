package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// P2-F03b contract change (总指挥 2026-12-30; combat-and-items.md 合同变更):
// the post-heal timing. A handler implementing api.HealWatcher is called
// after a heal of its holder resolves, with the heal's result and the
// target's HP; it cannot change the heal, and acts only through the
// context (here a shield row by ApplyEffect).

const (
	f03bHeal   = api.EffectID("bcd_a2_heal")   // an instant heal row
	f03bShield = api.EffectID("bcd_h2_shield") // a shield row the probe lands
)

// healProbe records each post-heal call and the context's view of the
// target's HP at that moment; with shield set it lands that row on the
// healed target (a follow-up through the context, rule D3 way 2).
type healProbe struct {
	api.BaseEffect
	evs    *[]api.HealEvent
	hps    *[]int64
	shield api.EffectID
}

func (p healProbe) OnHealed(ctx api.Context, _ api.EffectInstance, ev api.HealEvent) error {
	*p.evs = append(*p.evs, ev)
	hp, _, _ := ctx.HP(ev.Target)
	*p.hps = append(*p.hps, hp)
	if p.shield == "" {
		return api.ErrNotFired
	}
	return ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: p.shield})
}

var _ api.HealWatcher = healProbe{}

// f03bFixture registers probe under "f03b_probe" with the probe row's
// trigger; the probe is mounted on the healer.
func f03bFixture(t *testing.T, probe healProbe, trigger map[string]any) *fixture {
	t.Helper()
	reg := api.NewRegistry()
	if err := reg.RegisterEffect("f03b_probe", probe); err != nil {
		t.Fatal(err)
	}
	return New(t, Options{Registry: reg, Effects: []map[string]any{
		{"id": "f03b_probe", "effect_id": "f03b_probe", "effect_kind": "TAG", "handler_id": "f03b_probe", "duration_ms": int64(600_000),
			"trigger": trigger},
	}}).(*fixture)
}

// The timing hands the handler the settled heal: healer, target, row,
// raw, effective and overheal, the target's HP after the heal and its max
// HP; the context reads the same HP. A heal on a full target reports no
// effective heal and all of it as overheal.
func TestF03bPostHealEvent(t *testing.T) {
	var evs []api.HealEvent
	var hps []int64
	f := f03bFixture(t, healProbe{evs: &evs, hps: &hps}, map[string]any{"event": "HEAL"})
	me := f.Caster(CasterSpec{Class: "bcd", Node: 5})
	friend := f.Caster(CasterSpec{Class: "bcd", Node: 5, At: api.Vec2{X: 2000}})
	f.ApplyEffect(me, me, "f03b_probe")
	maxHP := f.Stat(friend, attr.StatHPMax)
	f.SetHP(friend, maxHP/5)
	before := f.HP(friend)
	f.ApplyEffect(me, friend, f03bHeal)
	if len(evs) != 1 {
		t.Fatalf("post-heal calls %+v", evs)
	}
	ev := evs[0]
	if ev.Healer != me || ev.Target != friend || ev.Effect != f03bHeal || ev.Effective != f.HP(friend)-before || ev.Effective <= 0 ||
		ev.HP != f.HP(friend) || ev.MaxHP != maxHP || ev.Raw < ev.Effective || hps[0] != f.HP(friend) {
		t.Fatalf("event %+v (context HP %d), friend HP %d from %d of %d", ev, hps[0], f.HP(friend), before, maxHP)
	}
	f.SetHP(friend, maxHP)
	f.Advance(1000)
	f.ApplyEffect(me, friend, f03bHeal)
	if len(evs) != 2 || evs[1].Effective != 0 || evs[1].Overheal <= 0 || evs[1].HP != maxHP {
		t.Fatalf("heal on a full target: %+v", evs)
	}
}

// Only the healer's handlers are called (not the target's), a handler
// without the timing is not let through (no fire recorded), and the
// follow-up shield lands on the target without changing the heal: the
// same heal heals the same amount with and without the probe.
func TestF03bPostHealReadOnlyFollowUp(t *testing.T) {
	healOnce := func(probe bool) (healed, shield int64, calls int) {
		var evs []api.HealEvent
		var hps []int64
		f := f03bFixture(t, healProbe{evs: &evs, hps: &hps, shield: f03bShield}, map[string]any{"event": "HEAL"})
		me := f.Caster(CasterSpec{Class: "bcd", Node: 5})
		friend := f.Caster(CasterSpec{Class: "bcd", Node: 5, At: api.Vec2{X: 2000}})
		f.ApplyEffect(friend, friend, "f03b_probe") // the target's own probe: never called for heals it receives
		if probe {
			f.ApplyEffect(me, me, "f03b_probe")
		}
		f.SetHP(friend, f.Stat(friend, attr.StatHPMax)/5)
		before := f.HP(friend)
		f.ApplyEffect(me, friend, f03bHeal)
		for _, x := range f.Fires(friend) {
			t.Errorf("the target's probe fired %+v", x)
		}
		return f.HP(friend) - before, f.Shield(friend), len(evs)
	}
	plain, noShield, n0 := healOnce(false)
	withProbe, shield, n1 := healOnce(true)
	if n0 != 0 || n1 != 1 {
		t.Fatalf("calls %d without the healer's probe, %d with", n0, n1)
	}
	if plain != withProbe || plain <= 0 {
		t.Fatalf("heal %d with the probe, %d without", withProbe, plain)
	}
	if noShield != 0 || shield <= 0 {
		t.Fatalf("shield %d with the probe's follow-up, %d without", shield, noShield)
	}
}

// The row's trigger gates the timing: TARGET_HP_BELOW_<n> holds when the
// target was below n% of its max HP before the heal (a miss is no fire:
// the interval is not spent), and icd_ms keeps one fire per window across
// heals.
func TestF03bPostHealConditionAndInterval(t *testing.T) {
	var evs []api.HealEvent
	var hps []int64
	f := f03bFixture(t, healProbe{evs: &evs, hps: &hps, shield: f03bShield},
		map[string]any{"event": "HEAL", "condition": "TARGET_HP_BELOW_30", "icd_ms": int64(10_000)})
	if s, ok := f.TriggerSource("f03b_probe"); !ok || s.Event != "HEAL" || s.Interval != 10_000 {
		t.Fatalf("trigger source %+v %v", s, ok)
	}
	me := f.Caster(CasterSpec{Class: "bcd", Node: 5})
	friend := f.Caster(CasterSpec{Class: "bcd", Node: 5, At: api.Vec2{X: 2000}})
	f.ApplyEffect(me, me, "f03b_probe")
	maxHP := f.Stat(friend, attr.StatHPMax)
	heal := func(hp int64) int64 {
		f.SetHP(friend, hp)
		f.ent(friend).Combat.Shields = nil
		f.ApplyEffect(me, friend, f03bHeal)
		return f.Shield(friend)
	}
	if s := heal(maxHP * 31 / 100); s != 0 || len(evs) != 0 {
		t.Fatalf("heal at 31%%: shield %d, calls %d", s, len(evs))
	}
	f.Advance(500)
	if s := heal(maxHP*30/100 - 1); s <= 0 || len(evs) != 1 {
		t.Fatalf("heal just below 30%%: shield %d, calls %d", s, len(evs))
	}
	f.Advance(9_000)
	if s := heal(maxHP / 10); s != 0 || len(evs) != 1 {
		t.Fatalf("heal within the 10 s window: shield %d, calls %d", s, len(evs))
	}
	f.Advance(1_000)
	if s := heal(maxHP / 10); s <= 0 || len(evs) != 2 {
		t.Fatalf("heal after the window: shield %d, calls %d", s, len(evs))
	}
}

// A heal area's ticks are periodic settlements, not root events (05 §8.1):
// they call no post-heal timing.
func TestF03bHealAreaTicksCallNothing(t *testing.T) {
	var evs []api.HealEvent
	var hps []int64
	f := f03bFixture(t, healProbe{evs: &evs, hps: &hps}, map[string]any{"event": "HEAL"})
	me := f.Caster(CasterSpec{Class: "bcd", Manual: "bcd_hui", Node: 5, Skills: []api.SkillID{"bcd_h1"}})
	friend := f.Caster(CasterSpec{Class: "bcd", Node: 5, At: api.Vec2{X: 1000}})
	f.ApplyEffect(me, me, "f03b_probe")
	f.SetHP(friend, f.Stat(friend, attr.StatHPMax)/5)
	before := f.HP(friend)
	f.Cast(me, "bcd_h1", Aim{Point: api.Vec2{X: 1000}})
	f.Advance(5_000)
	if f.HP(friend) <= before {
		t.Fatal("生息阵 healed nothing")
	}
	if len(evs) != 0 {
		t.Fatalf("heal area ticks called the post-heal timing: %+v", evs)
	}
}

// groupHealer heals each of its targets in order at the commit, all under
// the cast's one root event (a group heal).
type groupHealer struct {
	api.BaseSkill
	targets *[]api.EntityID
}

func (g groupHealer) OnCommit(ctx api.Context, _ api.Cast) error {
	for _, t := range *g.targets {
		if _, err := ctx.Heal(api.HealSpec{Target: t, From: api.SettleRef{Effect: f03bHeal}}); err != nil {
			return err
		}
	}
	return nil
}

// One window, one fire (总指挥 2026-12-30 ④): a group heal under one root
// event gives the watcher's follow-up only to the first target that meets
// its condition; the interval comes before the once-per-target rule of hit
// hooks.
func TestF03bGroupHealOneFirePerWindow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		shares []int64 // each target's HP before the heal, percent of max
		want   int     // index of the target that gets the shield
	}{{"both low: the first", []int64{20, 10}, 0}, {"first high: the second", []int64{50, 10}, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			var evs []api.HealEvent
			var hps []int64
			var targets []api.EntityID
			reg := api.NewRegistry()
			if err := reg.RegisterEffect("f03b_probe", healProbe{evs: &evs, hps: &hps, shield: f03bShield}); err != nil {
				t.Fatal(err)
			}
			if err := reg.RegisterSkill("f03b_group", groupHealer{targets: &targets}); err != nil {
				t.Fatal(err)
			}
			f := New(t, Options{Registry: reg, Behaviors: map[api.SkillID]api.BehaviorID{"qmj_a0": "f03b_group"}, Effects: []map[string]any{
				{"id": "f03b_probe", "effect_id": "f03b_probe", "effect_kind": "TAG", "handler_id": "f03b_probe", "duration_ms": int64(600_000),
					"trigger": map[string]any{"event": "HEAL", "condition": "TARGET_HP_BELOW_30", "icd_ms": int64(10_000)}},
			}}).(*fixture)
			me := f.Caster(CasterSpec{Class: "qmj", Node: 5})
			d := f.Dummy(DummySpec{HPMax: 1 << 40, At: api.Vec2{X: 1500}})
			for i, pct := range tc.shares {
				p := f.Caster(CasterSpec{Class: "bcd", Node: 5, At: api.Vec2{Y: 2000 * num.Millimetres(i+1)}})
				f.SetHP(p, f.Stat(p, attr.StatHPMax)*pct/100)
				targets = append(targets, p)
			}
			f.ApplyEffect(me, me, "f03b_probe")
			f.Cast(me, "qmj_a0", Aim{Target: d})
			f.Advance(300)
			if len(evs) == 0 {
				t.Fatal("the group heal called no post-heal timing")
			}
			for i, p := range targets {
				if got := f.Shield(p); (i == tc.want) != (got > 0) {
					t.Errorf("target %d (%d%% HP) shield %d; want only target %d shielded", i, tc.shares[i], got, tc.want)
				}
			}
		})
	}
}
