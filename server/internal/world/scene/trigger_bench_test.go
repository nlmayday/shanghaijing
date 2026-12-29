package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// countOnly is a trigger source hook that only counts (no derived effect:
// the kernel forgets the fire again), as a hit-counter node passive does
// on its counting hits.
type countOnly struct {
	api.BaseEffect
	n *int
}

func (c countOnly) OnHit(api.Context, api.EffectInstance, api.HitEvent) error {
	*c.n++
	return nil
}

// The hit hooks of one direct hit with two trigger sources on the
// attacker (P2-A05): letThrough's caps and the fire bookkeeping of a
// counting call and of a call held back by its interval allocate nothing.
func BenchmarkTriggerHooks(b *testing.B) {
	n := 0
	r := newBehaveRig(b, behaveOpts{reg: registry(b, nil, map[api.HandlerID]api.EffectHandler{
		"trig_hit": countOnly{n: &n}, "trig_icd": countOnly{n: &n},
	}), effects: trigRows})
	r.apply(b, r.pl, r.pl, "trig_hit")
	r.apply(b, r.pl, r.pl, "trig_icd")
	at := r.at()
	root := uint64(1)
	b.ReportAllocs()
	for b.Loop() {
		root++
		at += 50
		r.sc.HitHooksForBench(zone.Tick{Seq: root, At: at}, r.pl, r.dummy, root)
	}
	if n == 0 {
		b.Fatal("no hook ran")
	}
}

func TestTriggerHooksAllocs(t *testing.T) {
	n := 0
	r := newBehaveRig(t, behaveOpts{reg: registry(t, nil, map[api.HandlerID]api.EffectHandler{
		"trig_hit": countOnly{n: &n}, "trig_icd": countOnly{n: &n},
	}), effects: trigRows})
	r.apply(t, r.pl, r.pl, "trig_hit")
	r.apply(t, r.pl, r.pl, "trig_icd")
	at, root := r.at(), uint64(1)
	step := func() {
		root++
		at += num.Millis(50)
		r.sc.HitHooksForBench(zone.Tick{Seq: root, At: at}, r.pl, r.dummy, root)
	}
	step()
	if a := testing.AllocsPerRun(100, step); a != 0 {
		t.Fatalf("hit hooks allocate %v times", a)
	}
	if n < 100 {
		t.Fatalf("hooks ran %d times", n)
	}
}
