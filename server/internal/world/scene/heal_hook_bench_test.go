package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// healCount is a post-heal watcher that only reads (no follow-up: the
// kernel forgets the fire again).
type healCount struct {
	api.BaseEffect
	n *int
}

func (c healCount) OnHealed(api.Context, api.EffectInstance, api.HealEvent) error {
	*c.n++
	return api.ErrNotFired
}

// healHookRows: a watcher on every heal, one gated by an HP condition and an
// interval, and a hit-only handler the heal dispatch skips.
var healHookRows = []map[string]any{
	probeRow("heal_any", map[string]any{"event": "HEAL"}),
	probeRow("heal_low", map[string]any{"event": "HEAL", "condition": "TARGET_HP_BELOW_30", "icd_ms": int64(10_000)}),
	probeRow("trig_hit", map[string]any{"event": "HIT"}),
}

func healHookRig(tb testing.TB, n *int) *behaveRig {
	tb.Helper()
	r := newBehaveRig(tb, behaveOpts{reg: registry(tb, nil, map[api.HandlerID]api.EffectHandler{
		"heal_any": healCount{n: n}, "heal_low": healCount{n: n}, "trig_hit": countOnly{n: n},
	}), effects: healHookRows})
	for _, id := range []string{"heal_any", "heal_low", "trig_hit"} {
		r.apply(tb, r.pl, r.pl, id)
	}
	r.pl.Combat.HP = 1 // below the threshold: heal_low passes its condition
	return r
}

// The post-heal dispatch of one heal with three handler instances on the
// healer (P2-F03b): the timing check, letThrough, the call and the fire
// bookkeeping allocate nothing.
func BenchmarkHealHooks(b *testing.B) {
	n := 0
	r := healHookRig(b, &n)
	at := r.at()
	seq := uint64(1)
	b.ReportAllocs()
	for b.Loop() {
		seq++
		at += 50
		r.sc.HealHooksForBench(zone.Tick{Seq: seq, At: at}, r.pl, r.pl)
	}
	if n == 0 {
		b.Fatal("no hook ran")
	}
}

func TestHealHooksAllocs(t *testing.T) {
	n := 0
	r := healHookRig(t, &n)
	at, seq := r.at(), uint64(1)
	step := func() {
		seq++
		at += num.Millis(50)
		r.sc.HealHooksForBench(zone.Tick{Seq: seq, At: at}, r.pl, r.pl)
	}
	step()
	if a := testing.AllocsPerRun(100, step); a != 0 {
		t.Fatalf("post-heal hooks allocate %v times", a)
	}
	if n < 200 {
		t.Fatalf("hooks ran %d times, want both watchers on every heal", n)
	}
}
