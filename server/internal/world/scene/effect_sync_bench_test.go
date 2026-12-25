package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// dotScene is an area rig with 200 more entities each carrying a long
// damage over time, a slow and a shield (P2-S07g per-tick effect path),
// all already told once.
func dotScene(tb testing.TB) (*castRig, []*entity.Entity) {
	tb.Helper()
	r, _ := areaRig(tb, nil, nil)
	r.apply(tb, r.pl, r.dummy, "t_dot")
	dot := r.dummy.Combat.Effects[0]
	dot.ExpiresAt = 1 << 40
	var ents []*entity.Entity
	for range 200 {
		e, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Alive: true, Move: move.NewMover(far, 0, 0)})
		if err != nil {
			tb.Fatal(err)
		}
		if err := r.sc.ApplyStatus(r.now(), r.pl, e, "slow", 1, 1<<40); err != nil {
			tb.Fatal(err)
		}
		e.Combat.Effects = append(e.Combat.Effects, dot)
		e.Combat.Shields = append(e.Combat.Shields, combat.Shield{ID: "t_shield#1", Kind: "t_shield", Remaining: 100, ExpiresAt: 1 << 40})
		ents = append(ents, e)
	}
	r.tick()
	return r, ents
}

// BenchmarkEffectSyncTick200 is one tick's effect downlink pass with 200
// entities carrying effects that do not change (DOT ticks are no change):
// nothing is sent, nothing allocated.
func BenchmarkEffectSyncTick200(b *testing.B) {
	r, _ := dotScene(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.sc.EffectSyncForTest(zone.Tick{Seq: r.n + uint64(i) + 1, At: r.at() + num.Millis(i+1)})
	}
}

// The effect downlink pass allocates nothing while no effect changes
// (AGENTS.md §5 hot path).
func TestEffectSyncAllocs(t *testing.T) {
	r, ents := dotScene(t)
	if len(ents[0].EffectView) != 3 {
		t.Fatalf("effects told: %v", ents[0].EffectView)
	}
	seq := r.n
	allocs := testing.AllocsPerRun(100, func() {
		seq++
		r.sc.EffectSyncForTest(zone.Tick{Seq: seq, At: num.Millis(seq * 50)})
	})
	if allocs != 0 {
		t.Fatalf("effect sync pass: %.1f allocs", allocs)
	}
}
