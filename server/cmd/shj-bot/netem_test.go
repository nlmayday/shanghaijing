package main

import (
	"testing"
	"time"
)

// Without loss every message arrives one latency later.
func TestDelayLineLatency(t *testing.T) {
	d := newDelayLine(300*time.Millisecond, 0, 1)
	t0 := time.Unix(1000, 0)
	for i := 0; i < 10; i++ {
		at := t0.Add(time.Duration(i) * 50 * time.Millisecond)
		if got := d.deliverAt(at); !got.Equal(at.Add(300 * time.Millisecond)) {
			t.Fatalf("message %d delivered at %v, want %v", i, got, at.Add(300*time.Millisecond))
		}
	}
}

// A lost message is retransmitted one round trip later (2 × latency) and,
// as on TCP, holds back everything sent after it (head-of-line blocking):
// delivery times never go backwards. The loss rate converges to the
// configured basis points.
func TestDelayLineLossAndOrder(t *testing.T) {
	const n = 20000
	d := newDelayLine(300*time.Millisecond, 800, 7)
	t0 := time.Unix(1000, 0)
	var prev time.Time
	late := 0
	for i := 0; i < n; i++ {
		at := t0.Add(time.Duration(i) * 50 * time.Millisecond)
		got := d.deliverAt(at)
		if got.Before(prev) {
			t.Fatalf("message %d delivered at %v before message %d at %v", i, got, i-1, prev)
		}
		if got.Sub(at) < 300*time.Millisecond {
			t.Fatalf("message %d arrived after %v, under the latency", i, got.Sub(at))
		}
		if got.Sub(at) >= 900*time.Millisecond {
			late++
		}
		prev = got
	}
	if d.lost < n*6/100 || d.lost > n*10/100 {
		t.Fatalf("lost %d of %d, want about 8%%", d.lost, n)
	}
	if late == 0 {
		t.Fatalf("no message was delayed by a retransmission")
	}
}
