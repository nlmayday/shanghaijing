package scene_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// probeRow is an effects row with a handler for hook tests, kept for ten
// minutes; trigger is its effects.trigger (nil: none).
func probeRow(id string, trigger map[string]any) map[string]any {
	r := map[string]any{"id": id, "effect_id": id, "effect_kind": "TAG", "handler_id": id, "duration_ms": int64(600_000)}
	if trigger != nil {
		r["trigger"] = trigger
	}
	return r
}

var hookRows = []map[string]any{
	probeRow("probe_any", nil),
	probeRow("probe_icd", map[string]any{"event": "HIT", "icd_ms": int64(1000)}),
	probeRow("probe_cond", map[string]any{"event": "HIT", "condition": "TARGET_HAS_FLAW"}),
	{"id": "probe_note", "effect_id": "probe_note", "effect_kind": "TAG"},
}

// noteHit is a hook body making a derived effect (a no-op row on the
// target), so the call counts as a fire of its trigger source (P2-A05: a
// call that makes nothing fired nothing and leaves the interval alone).
func noteHit(ctx api.Context, _ api.EffectInstance, ev api.HitEvent) error {
	return ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: "probe_note"})
}

// hookRig is a behave rig whose 斩风 (qmj_a1) puts probe_any on the
// caster and the dummy and probe_icd, probe_cond on the caster at its
// commit, then settles generically.
func hookRig(t *testing.T, calls *[]string, onHit func(api.Context, api.EffectInstance, api.HitEvent) error) *behaveRig {
	t.Helper()
	put := false
	setup := probe{name: "setup", calls: &[]string{}, commit: func(ctx api.Context, c api.Cast) error {
		if put {
			return nil
		}
		put = true
		for _, sp := range []api.EffectSpec{{Target: c.Caster, Effect: "probe_any"}, {Target: 3, Effect: "probe_any"},
			{Target: c.Caster, Effect: "probe_icd"}, {Target: c.Caster, Effect: "probe_cond"}} {
			if err := ctx.ApplyEffect(sp); err != nil {
				return err
			}
		}
		return nil
	}}
	hs := map[api.HandlerID]api.EffectHandler{
		"probe_any":  recorder{id: "probe_any", calls: calls, hit: onHit},
		"probe_icd":  recorder{id: "probe_icd", calls: calls, hit: noteHit},
		"probe_cond": recorder{id: "probe_cond", calls: calls},
	}
	reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"setup": setup}, hs)
	return newBehaveRig(t, behaveOpts{reg: reg, behaviors: map[string]string{"qmj_a1": "setup"}, effects: hookRows})
}

func hooksOf(calls []string, prefix string) []string {
	var out []string
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) && !strings.Contains(c, " apply ") {
			out = append(out, c)
		}
	}
	return out
}

// Every settled direct hit calls OnTakeHit of the target's effects, then
// OnHit of the attacker's, in container order, then OnKill on a lethal
// hit. A row's trigger filters first: event, condition (TARGET_HAS_<S>)
// and icd_ms.
func TestEffectHitHooks(t *testing.T) {
	var calls []string
	r := hookRig(t, &calls, nil)
	pl, dm := r.pl.ID, r.dummy.ID

	r.castFully("qmj_a1")
	want := []string{
		fmt.Sprintf("probe_any takehit %d %d→%d qmj_a1", dm, pl, dm),
		fmt.Sprintf("probe_any hit %d %d→%d qmj_a1 d0", pl, pl, dm),
		fmt.Sprintf("probe_icd hit %d %d→%d qmj_a1 d0", pl, pl, dm),
	}
	if got := hooksOf(calls, "probe_"); !slices.Equal(got, want) {
		t.Fatalf("hooks of 斩风 %q, want %q", got, want)
	}

	// With 破绽 on the dummy within the ICD: probe_cond joins, probe_icd
	// is held back.
	calls = calls[:0]
	if err := r.sc.ApplyStatus(r.cur(), r.pl, r.dummy, "flaw", 1, 0); err != nil {
		t.Fatal(err)
	}
	r.tick(r.cast("qmj_a3", 0, 0))
	r.ticks(8)
	want = []string{
		fmt.Sprintf("probe_any takehit %d %d→%d qmj_a3", dm, pl, dm),
		fmt.Sprintf("probe_any hit %d %d→%d qmj_a3 d0", pl, pl, dm),
		fmt.Sprintf("probe_cond hit %d %d→%d qmj_a3 d0", pl, pl, dm),
	}
	if got := hooksOf(calls, "probe_"); !slices.Equal(got, want) {
		t.Fatalf("hooks of 破军斩 %q, want %q", got, want)
	}

	// After the ICD the basic attack fires probe_icd again; a lethal hit
	// ends with OnKill, and the victim's instance gets OnExpire(DEATH),
	// which only cleans up (ISS-271③).
	calls = calls[:0]
	r.ticks(40)
	r.dummy.Combat.HP = 1
	r.tick(r.cast("qmj_a0", dm, 0))
	r.ticks(4)
	want = []string{
		fmt.Sprintf("probe_any takehit %d %d→%d qmj_a0", dm, pl, dm),
		fmt.Sprintf("probe_any hit %d %d→%d qmj_a0 d0", pl, pl, dm),
		fmt.Sprintf("probe_icd hit %d %d→%d qmj_a0 d0", pl, pl, dm),
		fmt.Sprintf("probe_cond hit %d %d→%d qmj_a0 d0", pl, pl, dm),
		fmt.Sprintf("probe_any kill %d %d→%d qmj_a0", pl, pl, dm),
		fmt.Sprintf("probe_any expire %d DEATH", dm),
	}
	if got := hooksOf(calls, "probe_"); !slices.Equal(got, want) {
		t.Fatalf("hooks of the lethal basic attack %q, want %q", got, want)
	}
}

// A settlement made inside a hit hook is a derived event at depth 1: with
// trigger.max_depth 1 it calls no hooks, and a character settles at most
// trigger.rate_per_second derived events per second (the rest are
// refused).
func TestDerivedHitsLimited(t *testing.T) {
	var calls []string
	var errs []error
	derived := func(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
		if e.Holder != ev.Attacker || ev.Depth != 0 {
			return nil
		}
		for range 6 {
			if _, err := ctx.Damage(api.DamageSpec{Target: ev.Target, From: api.SettleRef{Effect: "qmj_q2_field"}}); err != nil {
				errs = append(errs, err)
			}
		}
		return nil
	}
	r := hookRig(t, &calls, derived)
	pl, dm := r.pl.ID, r.dummy.ID
	r.castFully("qmj_a1")
	if n := len(*r.log); n != 6 {
		t.Fatalf("settlements %d, want 1 + 5 derived", n)
	}
	if len(errs) != 1 {
		t.Fatalf("refused derived settlements %v, want 1", errs)
	}
	hits := 0
	for _, c := range hooksOf(calls, "probe_any hit") {
		if c != fmt.Sprintf("probe_any hit %d %d→%d qmj_a1 d0", pl, pl, dm) {
			t.Fatalf("hook on a derived hit: %q", c)
		}
		hits++
	}
	if hits != 1 {
		t.Fatalf("probe_any OnHit %d times", hits)
	}
}
