package zone_test

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// counted is a recorder that reports a fixed population (zone.Census).
type counted struct {
	recorder
	players, monsters int
}

func (c *counted) Population() (int, int) { return c.players, c.monsters }

// DEC-2026-142④ / P1-D13: the loop reports the tick time distribution,
// the overrun count, the latest tick time and who is on the map.
func TestMetricsTickDistributionAndPopulation(t *testing.T) {
	clk := clock.NewFake(epoch)
	s := &counted{players: 200, monsters: 60}
	z, err := zone.New(zone.ConfigFrom(formalRuntime(t)), clk, s)
	if err != nil {
		t.Fatal(err)
	}
	// Ticks 5, 15, …, 95 take 12 ms, tick 100 takes 60 ms (an overrun),
	// the other 89 take 1 ms; tick 101, due during tick 100, takes none.
	s.hook = func(tk zone.Tick, p zone.Phase) {
		if p != zone.PhaseMovement {
			return
		}
		switch {
		case tk.Seq > 100:
		case tk.Seq == 100:
			clk.Advance(60 * time.Millisecond)
		case tk.Seq%10 == 5:
			clk.Advance(12 * time.Millisecond)
		default:
			clk.Advance(time.Millisecond)
		}
	}
	for k := 1; k <= 100; k++ {
		clk.Set(epoch.Add(time.Duration(k) * z.Interval()))
		if n := z.Pump(); n != 1 && k < 100 {
			t.Fatalf("pump %d ran %d ticks", k, n)
		}
	}
	m := z.Metrics()
	if m.Ticks != 101 || m.Overruns != 1 || m.MaxTick != 60*time.Millisecond {
		t.Fatalf("ticks %d overruns %d max %v", m.Ticks, m.Overruns, m.MaxTick)
	}
	var sum uint64
	for _, n := range m.TickHist {
		sum += n
	}
	if sum != 101 {
		t.Fatalf("histogram holds %d ticks, want 101: %v", sum, m.TickHist)
	}
	// 11–14 ms buckets (总指挥 2026-12-30, ISS-170): a 12 ms tick reads as
	// 12 ms, not as the 15 ms line.
	if m.TickHist[0] != 1 || m.TickHist[3] != 89 || m.TickHist[8] != 10 || m.TickHist[17] != 1 {
		t.Fatalf("histogram %v, want 1 in ≤100µs, 89 in ≤1ms, 10 in ≤12ms, 1 in ≤100ms", m.TickHist)
	}
	if m.P50 != time.Millisecond || m.P95 != 12*time.Millisecond || m.P99 != 12*time.Millisecond {
		t.Fatalf("P50 %v P95 %v P99 %v, want 1ms 12ms 12ms", m.P50, m.P95, m.P99)
	}
	if want := epoch.Add(101 * z.Interval()).UnixMilli(); int64(m.LastAt) != want {
		t.Fatalf("LastAt %d, want %d", m.LastAt, want)
	}
	if m.Players != 200 || m.Monsters != 60 {
		t.Fatalf("population %d players %d monsters, want 200 and 60", m.Players, m.Monsters)
	}
}

// A tick longer than every bound lands in the open bucket and its
// percentile is the longest tick.
func TestMetricsOpenBucketUsesMax(t *testing.T) {
	clk := clock.NewFake(epoch)
	r := &recorder{}
	z, err := zone.New(zone.ConfigFrom(formalRuntime(t)), clk, r)
	if err != nil {
		t.Fatal(err)
	}
	r.hook = func(tk zone.Tick, p zone.Phase) {
		if p == zone.PhaseMovement && tk.Seq == 1 {
			clk.Advance(400 * time.Millisecond)
		}
	}
	clk.Advance(z.Interval())
	z.Pump() // tick 1 takes 400 ms, the 8 ticks due meanwhile take none
	m := z.Metrics()
	if m.TickHist[zone.TickBucketCount-1] != 1 || m.P99 != 400*time.Millisecond || m.P50 != 100*time.Microsecond {
		t.Fatalf("open bucket %v P50 %v P99 %v", m.TickHist, m.P50, m.P99)
	}
}

// ISS-412 (总指挥 2026-12-31): 17.5, 20 and 22.5 ms sit between the 15 ms
// line and 25 ms, so a steady-state P99 near the 25 ms trigger reads
// exactly instead of as "15–25 ms".
func TestMetricsFineBucketsBetween15And25(t *testing.T) {
	clk := clock.NewFake(epoch)
	r := &recorder{}
	z, err := zone.New(zone.ConfigFrom(formalRuntime(t)), clk, r)
	if err != nil {
		t.Fatal(err)
	}
	r.hook = func(tk zone.Tick, p zone.Phase) {
		if p == zone.PhaseMovement {
			clk.Advance(19 * time.Millisecond)
		}
	}
	for k := 1; k <= 10; k++ {
		clk.Set(epoch.Add(time.Duration(k) * z.Interval()))
		z.Pump()
	}
	if m := z.Metrics(); m.P99 != 20*time.Millisecond || m.P50 != 20*time.Millisecond {
		t.Fatalf("19 ms ticks: P50 %v P99 %v, want the 20 ms bucket", m.P50, m.P99)
	}
	var between []time.Duration
	for _, b := range zone.TickBuckets {
		if b > 15*time.Millisecond && b < 25*time.Millisecond {
			between = append(between, b)
		}
	}
	want := []time.Duration{17500 * time.Microsecond, 20 * time.Millisecond, 22500 * time.Microsecond}
	if len(between) != len(want) || between[0] != want[0] || between[1] != want[1] || between[2] != want[2] {
		t.Fatalf("buckets between 15 and 25 ms: %v, want %v", between, want)
	}
}
