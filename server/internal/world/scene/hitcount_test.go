package scene_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// The kernel keeps per (holder's effect, target) hit counts on the
// holder's effect instance (Context.HitCount, IncHitCount, ResetHitCount;
// S06 addition for 杀伐炼气's "three hits on the same target"). A count
// starts at 0, counts per target, resets on request, and is cleared when
// the target dies, when the instance ends (here: it expires) and when the
// holder leaves combat. Without an instance of the effect, IncHitCount
// fails and HitCount is 0.
func TestContextHitCount(t *testing.T) {
	var got []string
	rec := func(f string, a ...any) { got = append(got, fmt.Sprintf(f, a...)) }
	var monster api.EntityID
	phase := 0
	step := func(ctx api.Context, c api.Cast) error {
		hc := ctx
		const dummy = api.EntityID(3)
		phase++
		switch phase {
		case 1:
			for _, id := range []api.EffectID{"probe_count", "probe_short"} {
				if err := ctx.ApplyEffect(api.EffectSpec{Target: c.Caster, Effect: id}); err != nil {
					return err
				}
			}
			a, _ := hc.IncHitCount("probe_count", dummy)
			b, _ := hc.IncHitCount("probe_count", dummy)
			m, _ := hc.IncHitCount("probe_count", monster)
			rec("count %d %d other %d now %d", a, b, m, hc.HitCount("probe_count", dummy))
			hc.ResetHitCount("probe_count", dummy)
			rec("reset %d", hc.HitCount("probe_count", dummy))
			n, _ := hc.IncHitCount("probe_count", dummy)
			s, _ := hc.IncHitCount("probe_short", dummy)
			_, err := hc.IncHitCount("qmj_a3_single_target", dummy)
			rec("again %d short %d unheld %v", n, s, err != nil)
			rep, err := ctx.Damage(api.DamageSpec{Target: monster, From: api.SettleRef{Skill: "qmj_a3"}})
			rec("lethal %v", rep.Applied.Lethal)
			return err
		case 2:
			_, err := hc.IncHitCount("probe_short", dummy)
			rec("dead %d kept %d expired %d %v", hc.HitCount("probe_count", monster), hc.HitCount("probe_count", dummy),
				hc.HitCount("probe_short", dummy), err != nil)
			if err := ctx.ApplyEffect(api.EffectSpec{Target: c.Caster, Effect: "probe_short"}); err != nil {
				return err
			}
			s, _ := hc.IncHitCount("probe_short", dummy)
			rec("reapplied %d", s)
		case 3:
			rec("out of combat %d", hc.HitCount("probe_count", dummy))
		}
		return nil
	}
	short := probeRow("probe_short", nil)
	short["duration_ms"] = int64(1000)
	var calls []string
	p := probe{name: "p", calls: &calls, commit: step}
	reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"p": p},
		map[api.HandlerID]api.EffectHandler{"probe_count": api.BaseEffect{}, "probe_short": api.BaseEffect{}})
	r := newBehaveRig(t, behaveOpts{reg: reg, behaviors: map[string]string{"qmj_a1": "p", "qmj_a3": "p"},
		effects: []map[string]any{probeRow("probe_count", nil), short}})
	m := r.monster(t, geom.Pt{X: start, Y: start + 20_000})
	m.Attrs.SetAnchors(attr.NodeAnchors{K: 100}) // defense K of a node (05 §4.1)
	m.Combat.HP = 1
	monster = api.EntityID(m.ID)
	r.castFully("qmj_a1") // phase 1, the monster dies
	r.ticks(28)           // 2 s after the commit: probe_short has expired
	r.castFully("qmj_a3") // phase 2
	r.ticks(200)          // 10 s: out of combat
	r.castFully("qmj_a1") // phase 3
	want := []string{"count 1 2 other 1 now 2", "reset 0", "again 1 short 1 unheld true", "lethal true",
		"dead 0 kept 1 expired 0 true", "reapplied 1", "out of combat 0"}
	if !slices.Equal(got, want) {
		t.Fatalf("hit counts %q, want %q (behaviour failures %d)", got, want, r.sc.BehaviorFailures())
	}
}
