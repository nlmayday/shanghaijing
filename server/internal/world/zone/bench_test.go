package zone_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// BenchmarkZoneTickEmpty is one tick of an empty map (P1-A01 完成标准: at
// most 20 µs and zero allocations; engineering initial value, reviewed
// after the first P1 measurement, ISS-046).
func BenchmarkZoneTickEmpty(b *testing.B) {
	clk := &manualClock{now: epoch}
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 1024}, clk, nopStepper{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clk.now = clk.now.Add(z.Interval())
		if z.Pump() != 1 {
			b.Fatal("tick did not run")
		}
	}
}

// The empty tick allocates nothing (完成标准, checked in make check).
func TestZoneTickEmptyAllocs(t *testing.T) {
	clk := &manualClock{now: epoch}
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 1024}, clk, nopStepper{})
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	allocs := testing.AllocsPerRun(1000, func() {
		clk.now = clk.now.Add(z.Interval())
		ran += z.Pump()
	})
	if allocs != 0 || ran < 1000 {
		t.Fatalf("empty tick: %.1f allocs, %d ticks", allocs, ran)
	}
}
