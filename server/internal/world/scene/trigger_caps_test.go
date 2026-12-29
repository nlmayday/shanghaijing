package scene_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A05: derived trigger caps on the runtime path (02_requirements/05
// §8.1, TC-TRIG-001).

// firer is an effect handler that records each hit timing it gets, as
// "<id> <timing> <holder> <attacker>→<target> r<root> d<depth>", and runs
// do (a derived settlement) at each; tick runs at OnTick.
type firer struct {
	api.BaseEffect
	id    string
	calls *[]string
	do    func(api.Context, api.EffectInstance, api.HitEvent) error
	tick  func(api.Context, api.EffectInstance, int) error
}

func (f firer) hook(ctx api.Context, timing string, e api.EffectInstance, ev api.HitEvent) error {
	*f.calls = append(*f.calls, fmt.Sprintf("%s %s %d %d→%d r%d d%d", f.id, timing, e.Holder, ev.Attacker, ev.Target, ev.Root, ev.Depth))
	if f.do != nil {
		return f.do(ctx, e, ev)
	}
	return nil
}

func (f firer) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	return f.hook(ctx, "hit", e, ev)
}

func (f firer) OnTakeHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	return f.hook(ctx, "takehit", e, ev)
}

func (f firer) OnTick(ctx api.Context, e api.EffectInstance, k int) error {
	if f.tick != nil {
		return f.tick(ctx, e, k)
	}
	return nil
}

// Rows of the trigger tests: handler rows kept ten minutes, a derived
// damage row that can crit, a mark row (a status, so its instance shows
// its root) and a ticking handler row.
var trigRows = []map[string]any{
	probeRow("trig_hit", map[string]any{"event": "HIT"}),
	probeRow("trig_crit", map[string]any{"event": "CRIT"}),
	probeRow("trig_icd", map[string]any{"event": "HIT", "icd_ms": int64(1000)}),
	probeRow("trig_take", map[string]any{"event": "TAKE_HIT"}),
	probeRow("trig_burst", nil),
	{"id": "trig_dmg", "effect_id": "trig_dmg", "effect_kind": "DAMAGE", "coefficient_fp": int64(5000), "can_crit": true},
	{"id": "trig_mark", "effect_id": "trig_mark", "effect_kind": "TAG", "status_id": "mark", "duration_ms": int64(5000)},
	{"id": "trig_tick", "effect_id": "trig_tick", "effect_kind": "TAG", "handler_id": "trig_tick", "duration_ms": int64(3000),
		"tick_interval_ms": int64(1000)},
}

// derivedDamage is a hook body settling trig_dmg on the hit's other party.
func derivedDamage(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	tgt := ev.Target
	if e.Holder == ev.Target {
		tgt = ev.Attacker
	}
	_, err := ctx.Damage(api.DamageSpec{Target: tgt, From: api.SettleRef{Effect: "trig_dmg"}})
	return err
}

// markTarget is a hook body putting trig_mark on the hit's target.
func markTarget(ctx api.Context, _ api.EffectInstance, ev api.HitEvent) error {
	return ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: "trig_mark"})
}

// trigRig is a behave rig with handlers hs over trigRows and skill
// modules mods (behaviors maps skills to them).
func trigRig(t *testing.T, hs map[api.HandlerID]api.EffectHandler, mods map[api.BehaviorID]api.SkillBehavior,
	behaviors map[string]string) *behaveRig {
	t.Helper()
	return newBehaveRig(t, behaveOpts{reg: registry(t, mods, hs), behaviors: behaviors, effects: trigRows})
}

func trigCalls(calls []string, prefix string) []string {
	var out []string
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// TC-TRIG-001 on the runtime path: a critical basic attack meets two
// trigger sources (one on HIT, one on CRIT); each settles its derived
// damage once, the derived damage crits again and triggers nothing.
func TestTriggersTCTRIG001Runtime(t *testing.T) {
	var calls []string
	r := trigRig(t, map[api.HandlerID]api.EffectHandler{
		"trig_hit":  firer{id: "trig_hit", calls: &calls, do: derivedDamage},
		"trig_crit": firer{id: "trig_crit", calls: &calls, do: derivedDamage},
	}, nil, nil)
	r.res.SetControl(resolve.Control{Crit: resolve.CritAlways})
	r.apply(t, r.pl, r.pl, "trig_hit")
	r.apply(t, r.pl, r.pl, "trig_crit")
	r.tick(r.cast("qmj_a0", r.dummy.ID, 0))
	r.ticks(6)
	if len(*r.log) != 3 {
		t.Fatalf("settlements %d, want the basic attack and 2 derived", len(*r.log))
	}
	for i, d := range *r.log {
		if !d.Applied.Critical {
			t.Fatalf("settlement %d not critical: %+v", i, d.Applied)
		}
	}
	root := (*r.log)[0].EventID
	want := []string{
		fmt.Sprintf("trig_hit hit %d %d→%d r%d d0", r.pl.ID, r.pl.ID, r.dummy.ID, root),
		fmt.Sprintf("trig_crit hit %d %d→%d r%d d0", r.pl.ID, r.pl.ID, r.dummy.ID, root),
	}
	if !slices.Equal(calls, want) {
		t.Fatalf("hook calls %q, want %q (derived damage triggers nothing)", calls, want)
	}
}

// secondMonster adds a hostile monster at p with the dummy's panel.
func secondMonster(t *testing.T, r *castRig, p geom.Pt) *entity.Entity {
	t.Helper()
	m := r.monster(t, p)
	setStat(m, attr.StatDef, 60)
	m.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	return m
}

// Once per root event: a trigger source fires once per target, also when
// the skill hits that target twice; a multi-target skill fires it once on
// each target, even with a declared interval (the interval runs between
// root events).
func TestTriggerOncePerTargetPerRoot(t *testing.T) {
	var calls []string
	twice := probe{name: "twice", calls: &[]string{}, hit: func(ctx api.Context, _ api.Cast, tgt api.EntityID) error {
		for range 2 {
			if _, err := ctx.SettleDefault(tgt); err != nil {
				return err
			}
		}
		return nil
	}}
	r := trigRig(t, map[api.HandlerID]api.EffectHandler{"trig_icd": firer{id: "trig_icd", calls: &calls, do: markTarget}},
		map[api.BehaviorID]api.SkillBehavior{"twice": twice}, map[string]string{"qmj_a3": "twice"})
	m2 := secondMonster(t, r.castRig, geom.Pt{X: start + 2000, Y: start + 500})
	r.apply(t, r.pl, r.pl, "trig_icd")
	r.tick(r.cast("qmj_a3", 0, 0))
	r.ticks(10)
	if len(*r.log) != 4 {
		t.Fatalf("settlements %d, want 2 targets × 2 hits", len(*r.log))
	}
	root := (*r.log)[0].EventID
	got := trigCalls(calls, "trig_icd hit")
	slices.Sort(got)
	want := []string{
		fmt.Sprintf("trig_icd hit %d %d→%d r%d d0", r.pl.ID, r.pl.ID, r.dummy.ID, root),
		fmt.Sprintf("trig_icd hit %d %d→%d r%d d0", r.pl.ID, r.pl.ID, m2.ID, root),
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("fires %q, want one per target %q", got, want)
	}
}

// A trigger source without a declared interval uses trigger.default_icd_ms:
// two root events (two attackers in one tick) fire it once; after the
// default interval it fires again.
func TestTriggerDefaultInterval(t *testing.T) {
	var calls []string
	_, b, _ := combatKit(t)
	def := b.Combat.Params.Triggers.DefaultICD
	mark := func(ctx api.Context, _ api.EffectInstance, ev api.HitEvent) error {
		return ctx.ApplyEffect(api.EffectSpec{Target: ev.Attacker, Effect: "trig_mark"})
	}
	r := trigRig(t, map[api.HandlerID]api.EffectHandler{"trig_take": firer{id: "trig_take", calls: &calls, do: mark}}, nil, nil)
	r.sc.SetLoadout(r.peer, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 5, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_a1"}})
	setStat(r.peer, attr.StatAtkMin, 100)
	setStat(r.peer, attr.StatAtkMax, 100)
	r.sc.Place(r.peer, geom.Pt{X: start, Y: start + 500})
	r.apply(t, r.pl, r.dummy, "trig_take")
	both := func() {
		r.n++
		tk := zone.Tick{Seq: r.n, At: r.at()}
		r.sc.Command(tk, &port.Command{Character: 8, Conn: "c8", Envelope: r.cast("qmj_a0", r.dummy.ID, 0)})
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: r.cast("qmj_a0", r.dummy.ID, 0)})
		for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
			r.sc.Phase(tk, p)
		}
		r.ticks(4)
	}
	both()
	if n := len(*r.log); n != 2 {
		t.Fatalf("settlements %d, want both basic attacks", n)
	}
	if got := trigCalls(calls, "trig_take takehit"); len(got) != 1 {
		t.Fatalf("fires within the default interval %q, want 1", got)
	}
	first := (*r.log)[0].EventID
	r.ticks(int(def/50) + 1)
	both()
	got := trigCalls(calls, "trig_take takehit")
	if len(got) != 2 || strings.Contains(got[1], fmt.Sprintf("r%d ", first)) {
		t.Fatalf("fires after the default interval %d ms %q, want a second one on a new root", def, got)
	}
}

// Above trigger.rate_per_second the excess derived settlement is dropped
// and logged with the character and root, never queued, and is not a
// behaviour failure.
func TestDerivedRateCapLogged(t *testing.T) {
	var calls []string
	burst := func(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
		for range 6 {
			if _, err := ctx.Damage(api.DamageSpec{Target: ev.Target, From: api.SettleRef{Effect: "trig_dmg"}}); err != nil {
				return err
			}
		}
		return nil
	}
	r := trigRig(t, map[api.HandlerID]api.EffectHandler{"trig_burst": firer{id: "trig_burst", calls: &calls, do: burst}}, nil, nil)
	r.apply(t, r.pl, r.pl, "trig_burst")
	r.tick(r.cast("qmj_a0", r.dummy.ID, 0))
	r.ticks(30)
	_, b, _ := combatKit(t)
	if want := 1 + b.Combat.Params.Triggers.RatePerWindow; len(*r.log) != want {
		t.Fatalf("settlements %d, want %d (the rest dropped, not queued)", len(*r.log), want)
	}
	root := (*r.log)[0].EventID
	var drops []string
	for _, w := range r.logs.warns {
		if strings.Contains(w, "derived settlement dropped") {
			drops = append(drops, w)
		}
	}
	if len(drops) != 1 || !strings.Contains(drops[0], fmt.Sprintf("entity=%d", r.pl.ID)) ||
		!strings.Contains(drops[0], fmt.Sprintf("root_event_id=%d", root)) || !strings.Contains(drops[0], "effect=trig_burst") {
		t.Fatalf("drop logs %q", drops)
	}
	if len(r.logs.errs) != 0 {
		t.Fatalf("a dropped settlement logged as a failure: %q", r.logs.errs)
	}
	if r.sc.DerivedDropped() != 1 {
		t.Fatalf("dropped counter %d", r.sc.DerivedDropped())
	}
}

// Every derived event carries its root event ID: the derived damage rolls
// on the root with its own hit sequence and a derived status instance
// keeps the root.
func TestDerivedEventsCarryRoot(t *testing.T) {
	var calls []string
	both := func(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
		if err := derivedDamage(ctx, e, ev); err != nil {
			return err
		}
		return markTarget(ctx, e, ev)
	}
	r := trigRig(t, map[api.HandlerID]api.EffectHandler{"trig_hit": firer{id: "trig_hit", calls: &calls, do: both}}, nil, nil)
	r.apply(t, r.pl, r.pl, "trig_hit")
	r.tick(r.cast("qmj_a0", r.dummy.ID, 0))
	r.ticks(6)
	if len(*r.log) != 2 {
		t.Fatalf("settlements %d", len(*r.log))
	}
	root, derived := (*r.log)[0], (*r.log)[1]
	if root.EventID == 0 || derived.EventID != root.EventID || derived.HitSeq == 0 || derived.HitSeq == root.HitSeq {
		t.Fatalf("derived damage rolled on event %d seq %d, root %d seq %d", derived.EventID, derived.HitSeq, root.EventID, root.HitSeq)
	}
	i := slices.IndexFunc(r.dummy.Combat.Effects, func(x entity.Effect) bool { return x.Effect == "trig_mark" })
	if i < 0 || r.dummy.Combat.Effects[i].Root != root.EventID {
		t.Fatalf("derived mark %+v, want root %d", r.dummy.Combat.Effects, root.EventID)
	}
}

// Damage over time, and what a ticking effect settles, are never root
// events: they call no hit trigger. A ticking effect's settlements carry
// the root of the cast that applied it.
func TestPeriodicSettlementsAreNotRoots(t *testing.T) {
	var calls []string
	tickDmg := func(ctx api.Context, e api.EffectInstance, _ int) error {
		_, err := ctx.Damage(api.DamageSpec{Target: e.Source, From: api.SettleRef{Effect: "trig_dmg"}})
		return err
	}
	put := false
	setup := probe{name: "setup", calls: &[]string{}, commit: func(ctx api.Context, c api.Cast) error {
		if put {
			return nil
		}
		put = true
		return ctx.ApplyEffect(api.EffectSpec{Target: 3, Effect: "trig_tick"})
	}}
	r := trigRig(t, map[api.HandlerID]api.EffectHandler{
		"trig_hit":  firer{id: "trig_hit", calls: &calls},
		"trig_take": firer{id: "trig_take", calls: &calls},
		"trig_tick": firer{id: "trig_tick", calls: &calls, tick: tickDmg},
	}, map[api.BehaviorID]api.SkillBehavior{"setup": setup}, map[string]string{"qmj_a1": "setup"})
	setStat(r.dummy, attr.StatAtkMin, 100)
	setStat(r.dummy, attr.StatAtkMax, 100)
	setStat(r.dummy, attr.StatCritMult, 15000)
	r.pl.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	r.apply(t, r.pl, r.pl, "trig_take")
	r.castFully("qmj_a1")
	root := (*r.log)[0].EventID
	calls = calls[:0]
	r.apply(t, r.pl, r.pl, "trig_hit")
	r.apply(t, r.pl, r.dummy, "n02_venom_dot")
	r.ticks(int(3500 / num.Millis(50)))
	var dot, ticked int
	for _, d := range (*r.log)[1:] {
		switch d.Target {
		case r.dummy.ID:
			dot++
		case r.pl.ID:
			ticked++
			if d.EventID != root {
				t.Errorf("ticking effect's damage on event %d, want the applying cast's root %d", d.EventID, root)
			}
		}
	}
	if dot == 0 || ticked != 3 {
		t.Fatalf("dot ticks %d, handler tick damage %d (%q, settle errors %d)", dot, ticked, r.logs.errs, r.sc.SettleErrors())
	}
	if len(calls) != 0 {
		t.Fatalf("periodic settlements called hit triggers: %q", calls)
	}
}
