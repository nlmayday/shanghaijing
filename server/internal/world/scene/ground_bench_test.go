package scene_test

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// groundCrowd is the ground rig with n drops spread in a 20 m square
// around the players (all in view), half protected, every drop's expiry
// far ahead.
func groundCrowd(tb testing.TB, n int, opts ...func(*scene.Config)) *groundRig {
	tb.Helper()
	g := newGroundRig(tb, opts...)
	recs := make([]lootplan.GroundDropRecord, n)
	for i := range n {
		r := g.record(int64(1000 + i))
		r.PosXMM += int32((i%20)*1000 - 10_000)
		r.PosYMM += int32((i/20)*1000 - 10_000)
		r.ExpiresAtUnixMs += 3_600_000
		if i%2 == 1 {
			r.State, r.ProtectedUntilUnixMs, r.Owner = lootplan.StatePublic, 0, lootplan.Owner{Kind: lootplan.OwnerNone}
		}
		recs[i] = r
	}
	g.restore(recs...)
	g.fr.take()
	return g
}

// tickBudget is one loop tick at world_runtime.tick_hz 20 (WORLD-RUNTIME-V1).
const tickBudget = 50 * time.Millisecond

// P2-A13 完成标准: a map with 200 ground drops keeps its loop tick within
// budget. The whole tick (every phase, the drops shown to two players,
// their protection and expiry timers) must average below a tenth of the
// tick interval, leaving the rest for the map's other work.
func TestTwoHundredDropsWithinTickBudget(t *testing.T) {
	g := groundCrowd(t, 200)
	const ticks = 400 // 20 s: every protection window ends meanwhile
	start := time.Now()
	for range ticks {
		g.tick()
		g.fr.take()
	}
	avg := time.Since(start) / ticks
	t.Logf("200 ground drops: %v per tick", avg)
	if avg > tickBudget/10 {
		t.Fatalf("200 ground drops: %v per tick, budget %v", avg, tickBudget/10)
	}
}

// BenchmarkGroundTick200 is one full scene tick with 200 ground drops in
// view of two players.
func BenchmarkGroundTick200(b *testing.B) {
	g := groundCrowd(b, 200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.tick()
		g.fr.take()
	}
}

// BenchmarkGroundTick200Waiting is BenchmarkGroundTick200 with the outcome
// waits on (ISS-394): a pickup in flight and the live drop load answered,
// so each tick also scans the pickups and the load state. It must allocate
// no more than BenchmarkGroundTick200.
func BenchmarkGroundTick200Waiting(b *testing.B) {
	g := groundCrowd(b, 200, withOutcomeWait, func(cfg *scene.Config) { cfg.LoadDrops = func(uint64) {} })
	g.sc.DropsLoaded(zone.Tick{Seq: g.n, At: g.at()}, 1, nil)
	g.tick(pickupEnv("r1", "1190")) // 1 m from the player, its own
	g.fr.take()
	if len(g.pickups) != 1 {
		b.Fatalf("pickups in flight %d", len(g.pickups))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.tick()
		g.fr.take()
	}
}
