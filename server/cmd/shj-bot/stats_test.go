package main

import (
	"testing"
	"time"
)

// Percentiles are nearest-rank on the recorded samples: P50 of 1..100 ms is
// 50 ms, P95 95 ms, P99 99 ms; an empty histogram reports zero.
func TestHistPercentilesNearestRank(t *testing.T) {
	var h hist
	if got := h.percentile(95); got != 0 {
		t.Fatalf("empty P95 = %v, want 0", got)
	}
	for i := 100; i >= 1; i-- {
		h.add(time.Duration(i) * time.Millisecond)
	}
	for _, c := range []struct {
		p    float64
		want time.Duration
	}{{50, 50 * time.Millisecond}, {95, 95 * time.Millisecond}, {99, 99 * time.Millisecond}, {100, 100 * time.Millisecond}} {
		if got := h.percentile(c.p); got != c.want {
			t.Errorf("P%v = %v, want %v", c.p, got, c.want)
		}
	}
	if h.count() != 100 {
		t.Errorf("count = %d, want 100", h.count())
	}
}

// Merging per-bot histograms gives the percentiles of all samples together.
func TestHistMerge(t *testing.T) {
	var a, b hist
	for i := 1; i <= 50; i++ {
		a.add(time.Duration(i) * time.Millisecond)
		b.add(time.Duration(50+i) * time.Millisecond)
	}
	var all hist
	all.merge(&a)
	all.merge(&b)
	if got := all.percentile(95); got != 95*time.Millisecond {
		t.Fatalf("merged P95 = %v, want 95ms", got)
	}
}

// The summary of a bot carries latency quantiles per intent class and the
// error counters, as the run output (D09 实现) requires.
func TestStatsSummary(t *testing.T) {
	s := newStats()
	for i := 1; i <= 20; i++ {
		s.latency(classMove, time.Duration(i)*time.Millisecond)
		s.latency(classSkill, time.Duration(10*i)*time.Millisecond)
	}
	s.count("correction.BUDGET")
	s.count("correction.BUDGET")
	s.count("error.RATE_LIMITED")
	sum := s.summary()
	if sum.Latency[classMove].P95Ms != 19 || sum.Latency[classSkill].P99Ms != 200 || sum.Latency[classMove].Count != 20 {
		t.Fatalf("latency summary = %+v", sum.Latency)
	}
	if sum.Counters["correction.BUDGET"] != 2 || sum.Counters["error.RATE_LIMITED"] != 1 {
		t.Fatalf("counters = %v", sum.Counters)
	}
	if sum.Errors != 1 {
		t.Fatalf("errors = %d, want 1 (only error.* counters)", sum.Errors)
	}
}

// Tick lateness is the client-side view of the server loop: each world
// frame's arrival minus its tick's slot (tick × interval). The trend of
// that offset is the loop's rate error against the bot's clock (positive:
// ticks fall behind — a backlog; negative: the loop's clock runs fast, as
// measured on the dev machine); the detrended residual minus its minimum is
// tick_late, which grows on ticks that take longer.
func TestTickLateness(t *testing.T) {
	s := newStats()
	base := time.Unix(1000, 0)
	const interval = 50 * time.Millisecond
	for tick := uint64(1); tick <= 100; tick++ {
		late := 2 * time.Millisecond
		if tick%10 == 0 {
			late = 12 * time.Millisecond
		}
		s.tickFrame(tick, interval, base.Add(time.Duration(tick)*interval+late))
	}
	sum := s.summary()
	q, ok := sum.Latency["tick_late"]
	if !ok || q.Count != 100 || q.P50Ms != 0 || q.P95Ms != 10 || q.MaxMs != 10 {
		t.Fatalf("tick_late = %+v", q)
	}
	if sum.TickRatePPM != 0 {
		t.Fatalf("rate = %v ppm, want 0", sum.TickRatePPM)
	}
	// A loop falling behind by 1 ms per 50 ms tick: +20000 ppm, and the
	// residual lateness stays flat.
	s = newStats()
	for tick := uint64(1); tick <= 100; tick++ {
		s.tickFrame(tick, interval, base.Add(time.Duration(tick)*interval+time.Duration(tick)*time.Millisecond))
	}
	sum = s.summary()
	if sum.TickRatePPM < 18000 || sum.TickRatePPM > 21000 {
		t.Fatalf("rate = %v ppm, want about 19600 (1 ms per 51 ms)", sum.TickRatePPM)
	}
	if q := sum.Latency["tick_late"]; q.MaxMs > 2 {
		t.Fatalf("detrended tick_late = %+v, want flat", q)
	}
}
