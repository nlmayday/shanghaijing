package move_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// openTerrain boxes the open field once, as the scene holds its map (a
// struct converted per call would allocate in the test, not the check).
var openTerrain move.Terrain = open

// fullGuard has a full recent path (two seconds of ticks walking east) and
// a claim track along it.
func fullGuard(tb testing.TB) (*move.Guard, *move.GuardRules) {
	tb.Helper()
	r := formalRules(tb)
	g := &move.Guard{}
	g.Init(&r, home, 0, speed)
	for k := int64(1); k <= int64(2*r.History); k++ {
		g.Check(&r, num.Millis(50*k), speed, east(250*(k-1)), east(250*k), false, openTerrain)
		g.Record(east(250*k), num.Millis(50*k))
	}
	return g, &r
}

// BenchmarkMoveValidate is one reported-position check against a full
// recent path (P1-A04 完成标准: at most 2 µs, engineering initial value).
func BenchmarkMoveValidate(b *testing.B) {
	g, r := fullGuard(b)
	n := int64(2 * r.History)
	at := east(250 * n)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// A claim one latency behind, on the path: the common case.
		g.Check(r, num.Millis(50*n), speed, at, east(250*(n-6)), i%2 == 0, openTerrain)
	}
}

// The check allocates nothing (AGENTS.md §5 hot path).
func TestMoveValidateAllocs(t *testing.T) {
	g, r := fullGuard(t)
	n := int64(2 * r.History)
	at := east(250 * n)
	allocs := testing.AllocsPerRun(200, func() {
		g.Check(r, num.Millis(50*n), speed, at, east(250*(n-6)), true, openTerrain)
		g.Check(r, num.Millis(50*n), speed, at, east(250*n+30_000), false, openTerrain) // a rejection
	})
	if allocs != 0 {
		t.Fatalf("%.1f allocs per check", allocs)
	}
}
