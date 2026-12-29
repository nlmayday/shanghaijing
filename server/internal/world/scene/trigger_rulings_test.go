package scene_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Controller rulings 2026-12-29 on the P2-A05 trigger caps (ISS-379,
// ISS-380, ISS-381).

// rulingRows are the rows of the ruling tests: a self-acting and a
// target-acting trigger source (effects trigger.acts_on), a counting
// trigger source (trigger.counting, default interval) completing every
// flat_value counted hits, and a self buff row.
var rulingRows = append(slices.Clone(trigRows),
	probeRow("trig_self", map[string]any{"event": "HIT", "icd_ms": int64(1000), "acts_on": "SELF"}),
	probeRow("trig_target", map[string]any{"event": "HIT", "icd_ms": int64(1000), "acts_on": "TARGET"}),
	withFlat(probeRow("trig_count", map[string]any{"event": "HIT", "counting": true}), 3),
	withFlat(probeRow("trig_count1", map[string]any{"event": "HIT", "counting": true}), 1),
	withFlat(probeRow("trig_plain1", map[string]any{"event": "HIT"}), 1),
	map[string]any{"id": "trig_buff", "effect_id": "trig_buff", "effect_kind": "TAG", "status_id": "mark", "duration_ms": int64(1000)},
)

func withFlat(r map[string]any, n int64) map[string]any {
	r["flat_value"] = n
	return r
}

// selfMark is a hook body putting trig_mark on the holder itself.
func selfMark(ctx api.Context, e api.EffectInstance, _ api.HitEvent) error {
	return ctx.ApplyEffect(api.EffectSpec{Target: e.Holder, Effect: "trig_mark"})
}

// counter is a counting node passive: every call counts the hit on its
// target (Context.IncHitCount); at the row's flat_value the count is
// complete and, when the kernel lets the payoff through
// (Context.CountComplete), the target gets trig_mark.
func counter(counts *int) func(api.Context, api.EffectInstance, api.HitEvent) error {
	return func(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
		d, _ := ctx.Effect(e.Effect)
		n, err := ctx.IncHitCount(e.Effect, ev.Target)
		if err != nil {
			return err
		}
		*counts++
		if int64(n) < d.Flat || !ctx.CountComplete(e.Effect, ev.Target) {
			return nil
		}
		return ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: "trig_mark"})
	}
}

// twoTargetRig is a rig whose qmj_a3 hits the dummy and a second monster
// once each, with handlers hs.
func twoTargetRig(t *testing.T, hs map[api.HandlerID]api.EffectHandler) (*behaveRig, *entity.Entity) {
	t.Helper()
	once := probe{name: "once", calls: &[]string{}, hit: func(ctx api.Context, _ api.Cast, tgt api.EntityID) error {
		_, err := ctx.SettleDefault(tgt)
		return err
	}}
	r := newBehaveRig(t, behaveOpts{reg: registry(t, map[api.BehaviorID]api.SkillBehavior{"once": once}, hs),
		behaviors: map[string]string{"qmj_a3": "once"}, effects: rulingRows})
	m2 := secondMonster(t, r.castRig, geom.Pt{X: start + 2000, Y: start + 500})
	return r, m2
}

// ISS-379: a trigger source whose derived effect acts on its holder
// (acts_on SELF) fires once per root event, however many targets the
// root hit; one acting on the hit target (acts_on TARGET) once per target.
func TestTriggerActsOnSelfOncePerRoot(t *testing.T) {
	var calls []string
	r, m2 := twoTargetRig(t, map[api.HandlerID]api.EffectHandler{
		"trig_self":   firer{id: "trig_self", calls: &calls, do: selfMark},
		"trig_target": firer{id: "trig_target", calls: &calls, do: markTarget},
	})
	r.apply(t, r.pl, r.pl, "trig_self")
	r.apply(t, r.pl, r.pl, "trig_target")
	r.tick(r.cast("qmj_a3", 0, 0))
	r.ticks(10)
	if len(*r.log) != 2 {
		t.Fatalf("settlements %d, want one on each of 2 targets", len(*r.log))
	}
	root := (*r.log)[0].EventID
	if got := trigCalls(calls, "trig_self hit"); len(got) != 1 {
		t.Fatalf("self-acting fires %q, want 1 under root %d", got, root)
	}
	got := trigCalls(calls, "trig_target hit")
	slices.Sort(got)
	want := []string{
		fmt.Sprintf("trig_target hit %d %d→%d r%d d0", r.pl.ID, r.pl.ID, r.dummy.ID, root),
		fmt.Sprintf("trig_target hit %d %d→%d r%d d0", r.pl.ID, r.pl.ID, m2.ID, root),
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("target-acting fires %q, want one per target %q", got, want)
	}
}

// hitEvery runs n hits of the player on tgt, every gap ms, each its own
// root event.
func hitEvery(r *behaveRig, tgt *entity.Entity, n int, gap num.Millis) {
	at, root := r.at(), uint64(1000)
	for range n {
		root++
		r.sc.HitHooksForBench(zone.Tick{Seq: root, At: at}, r.pl, tgt, root)
		at += gap
	}
}

// ISS-380: with hits closer than trigger.default_icd_ms (the 0.4 s
// attack interval floor), a counting trigger source counts every hit; only
// the payoff at count completion goes through the interval.
func TestCountingTriggerCountsEveryHit(t *testing.T) {
	counts := 0
	r := newBehaveRig(t, behaveOpts{reg: registry(t, nil, map[api.HandlerID]api.EffectHandler{
		"trig_count": firer{id: "trig_count", calls: &[]string{}, do: counter(&counts)},
	}), effects: rulingRows})
	_, b, _ := combatKit(t)
	gap := num.Millis(400)
	if def := b.Combat.Params.Triggers.DefaultICD; gap >= def {
		t.Fatalf("test gap %d not below the default interval %d", gap, def)
	}
	r.apply(t, r.pl, r.pl, "trig_count")
	hitEvery(r, r.dummy, 7, gap)
	if counts != 7 {
		t.Fatalf("counted %d of 7 hits", counts)
	}
	if fires := firesOn(r.pl, "trig_count"); fires != 2 {
		t.Fatalf("payoffs %d, want 2 (hits 3 and 6)", fires)
	}
}

// ISS-380: the payoff of a counting trigger source is held back within
// its interval; the count is kept, so the next counted hit after the
// interval pays off. A plain trigger source keeps the default interval on
// the call itself.
func TestCountingPayoffRespectsInterval(t *testing.T) {
	counts, plain := 0, 0
	r := newBehaveRig(t, behaveOpts{reg: registry(t, nil, map[api.HandlerID]api.EffectHandler{
		"trig_count1": firer{id: "trig_count1", calls: &[]string{}, do: counter(&counts)},
		"trig_plain1": firer{id: "trig_plain1", calls: &[]string{}, do: counter(&plain)},
	}), effects: rulingRows})
	r.apply(t, r.pl, r.pl, "trig_count1")
	r.apply(t, r.pl, r.pl, "trig_plain1")
	hitEvery(r, r.dummy, 3, 400) // 0, 400, 800 ms
	if counts != 3 {
		t.Fatalf("counting source counted %d of 3 hits", counts)
	}
	if fires := firesOn(r.pl, "trig_count1"); fires != 2 {
		t.Fatalf("counting payoffs %d, want 2 (0 and 800 ms; 400 ms held back)", fires)
	}
	if plain != 2 {
		t.Fatalf("plain source called %d times, want 2 (its interval gates the call)", plain)
	}
}

// ISS-380 (addendum): while the payoff is held back by the interval the
// count stops at the cap (the row's flat_value) and never grows past it;
// the next hit after the interval pays off and the count starts over.
func TestCountingCountStopsAtCap(t *testing.T) {
	cases := []struct {
		name      string
		gaps      []num.Millis // gap before each hit after the first
		wantCount int
		wantFires int
	}{
		{"held back by interval, hits keep coming", []num.Millis{100, 100, 100, 100}, 1, 1},
		{"held back, then interval passes", []num.Millis{100, 100, 100, 100, 600}, 0, 2},
		{"normal path unchanged", []num.Millis{600, 600}, 0, 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			counts := 0
			r := newBehaveRig(t, behaveOpts{reg: registry(t, nil, map[api.HandlerID]api.EffectHandler{
				"trig_count1": firer{id: "trig_count1", calls: &[]string{}, do: counter(&counts)},
			}), effects: rulingRows})
			r.apply(t, r.pl, r.pl, "trig_count1")
			at, root := r.at(), uint64(1000)
			hit := func(gap num.Millis) {
				at += gap
				root++
				r.sc.HitHooksForBench(zone.Tick{Seq: root, At: at}, r.pl, r.dummy, root)
				if n := r.pl.HitCount("trig_count1", r.dummy.ID); n > 1 {
					t.Fatalf("count %d above the cap 1", n)
				}
			}
			hit(0)
			for _, g := range c.gaps {
				hit(g)
			}
			if got := r.pl.HitCount("trig_count1", r.dummy.ID); got != c.wantCount {
				t.Fatalf("count %d, want %d", got, c.wantCount)
			}
			if fires := firesOn(r.pl, "trig_count1"); fires != c.wantFires {
				t.Fatalf("payoffs %d, want %d", fires, c.wantFires)
			}
		})
	}
}

func firesOn(e *entity.Entity, effect string) int {
	n := 0
	for _, f := range e.Combat.Fires {
		if f.Effect == effect {
			n++
		}
	}
	return n
}

// ISS-381 (总指挥 2026-12-29): at one instant a hit settles before an
// expiry, so a hit landing at the exact expiry instant still gets the buff.
// A first basic attack measures how many ticks a cast takes to land; the
// second is cast so that it lands on the buff's expiry tick.
func TestHitAtExpiryInstantKeepsBuff(t *testing.T) {
	var seen []bool
	r := newBehaveRig(t, behaveOpts{reg: registry(t, nil, map[api.HandlerID]api.EffectHandler{
		"trig_hit": firer{id: "trig_hit", calls: &[]string{}, do: func(ctx api.Context, e api.EffectInstance, _ api.HitEvent) error {
			seen = append(seen, ctx.Stacks(e.Holder, "mark") > 0)
			return nil
		}},
	}), effects: rulingRows})
	r.apply(t, r.pl, r.pl, "trig_hit")
	delay := landBasic(t, r)
	r.ticks(40) // the basic attack is ready again, the trigger interval past
	r.apply(t, r.pl, r.pl, "trig_buff")
	i := slices.IndexFunc(r.pl.Combat.Effects, func(x entity.Effect) bool { return x.Effect == "trig_buff" })
	if i < 0 {
		t.Fatal("no buff")
	}
	expiry := r.pl.Combat.Effects[i].ExpiresAt
	const step = num.Millis(50) // the rig's tick
	for r.at()+num.Millis(delay)*step < expiry {
		r.ticks(1)
	}
	seen = seen[:0]
	landBasic(t, r)
	if r.at() != expiry {
		t.Fatalf("second hit landed at %d, not the expiry instant %d", r.at(), expiry)
	}
	if len(seen) == 0 || !seen[0] {
		t.Fatalf("hit at the expiry instant %d saw the buff %v, want true", expiry, seen)
	}
	r.ticks(1)
	if r.pl.StacksOf("mark", 0) != 0 {
		t.Fatal("buff outlived its expiry")
	}
}

// landBasic casts the basic attack at the dummy and runs ticks until it
// settles; it returns the number of ticks that took (the landing tick
// included).
func landBasic(t *testing.T, r *behaveRig) int {
	t.Helper()
	n0 := len(*r.log)
	r.tick(r.cast("qmj_a0", r.dummy.ID, 0))
	for k := 1; k <= 40; k++ {
		if len(*r.log) > n0 {
			return k
		}
		r.ticks(1)
	}
	t.Fatal("basic attack never landed")
	return 0
}

// The counting path (step records, payoffs and held-back payoffs)
// allocates nothing in steady state.
func TestCountingTriggerAllocs(t *testing.T) {
	counts := 0
	r := newBehaveRig(t, behaveOpts{reg: registry(t, nil, map[api.HandlerID]api.EffectHandler{
		"trig_count1": countOnlyPayoff{n: &counts},
	}), effects: rulingRows})
	r.apply(t, r.pl, r.pl, "trig_count1")
	at, root := r.at(), uint64(1)
	step := func() {
		root++
		at += num.Millis(400)
		r.sc.HitHooksForBench(zone.Tick{Seq: root, At: at}, r.pl, r.dummy, root)
	}
	step()
	if a := testing.AllocsPerRun(100, step); a != 0 {
		t.Fatalf("counting hooks allocate %v times", a)
	}
	if counts < 100 {
		t.Fatalf("counted %d hits", counts)
	}
}

// countOnlyPayoff completes its count on every call (the kernel's hit
// counts are copy on write and allocate by design, so it keeps none) and
// at each let-through completion cuts a cooldown (a derived effect that
// allocates nothing).
type countOnlyPayoff struct {
	api.BaseEffect
	n *int
}

func (c countOnlyPayoff) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	*c.n++
	if !ctx.CountComplete(e.Effect, ev.Target) {
		return nil
	}
	_, err := ctx.ReduceCooldown("qmj_a1", 1)
	return err
}
