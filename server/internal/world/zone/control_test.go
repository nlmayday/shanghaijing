package zone_test

import (
	"errors"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

func controlled(t *testing.T) (*zone.Zone, *clock.Fake, *recorder) {
	t.Helper()
	clk := clock.NewFake(epoch)
	rec := &recorder{}
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 16, Controllable: true}, clk, rec)
	if err != nil {
		t.Fatal(err)
	}
	return z, clk, rec
}

// A time-controlled loop (test range, TR-20) pauses: no tick runs while
// the clock goes on, tasks still run; a step runs exactly the asked ticks;
// resuming continues from the paused time without a burst.
func TestZonePauseAndStep(t *testing.T) {
	z, clk, rec := controlled(t)
	clk.Advance(100 * time.Millisecond)
	if n := z.Pump(); n != 2 {
		t.Fatalf("running: %d ticks, want 2", n)
	}
	st, err := z.SetTime(zone.TimeControl{Paused: true})
	if err != nil || !st.Paused {
		t.Fatalf("pause %+v %v", st, err)
	}
	clk.Advance(time.Second)
	ran := false
	if err := z.Exec(func(zone.Tick) { ran = true }); err != nil {
		t.Fatal(err)
	}
	if n := z.Pump(); n != 0 || !ran {
		t.Fatalf("paused: %d ticks, task ran %v", n, ran)
	}
	if _, err := z.SetTime(zone.TimeControl{Paused: true, StepTicks: 3}); err != nil {
		t.Fatal(err)
	}
	if n := z.Pump(); n != 3 {
		t.Fatalf("step: %d ticks, want 3", n)
	}
	if n := z.Pump(); n != 0 {
		t.Fatalf("after step: %d ticks", n)
	}
	last := rec.ticks[len(rec.ticks)-1]
	if last.Seq != 5 || last.At != rec.ticks[1].At+150 {
		t.Fatalf("stepped ticks %+v", rec.ticks)
	}
	if _, err := z.SetTime(zone.TimeControl{}); err != nil {
		t.Fatal(err)
	}
	clk.Advance(50 * time.Millisecond)
	if n := z.Pump(); n != 1 {
		t.Fatalf("resumed: %d ticks, want 1 (no burst for the paused second)", n)
	}
}

// Speed scales how fast range time runs: at 2× two ticks are due per
// interval of the platform clock, at 0.5× one per two intervals.
func TestZoneSpeed(t *testing.T) {
	z, clk, _ := controlled(t)
	if _, err := z.SetTime(zone.TimeControl{SpeedBps: 20_000}); err != nil {
		t.Fatal(err)
	}
	clk.Advance(500 * time.Millisecond)
	if n := z.Pump(); n != 20 {
		t.Fatalf("2x over 500 ms: %d ticks, want 20", n)
	}
	st, err := z.SetTime(zone.TimeControl{SpeedBps: 5000})
	if err != nil || st.SpeedBps != 5000 {
		t.Fatalf("0.5x %+v %v", st, err)
	}
	clk.Advance(500 * time.Millisecond)
	if n := z.Pump(); n != 5 {
		t.Fatalf("0.5x over 500 ms: %d ticks, want 5", n)
	}
	for _, bad := range []zone.TimeControl{{SpeedBps: 1}, {SpeedBps: 1_000_000}, {StepTicks: 2}} {
		if _, err := z.SetTime(bad); !errors.Is(err, zone.ErrTimeControl) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

// An ordinary map's loop takes no time control.
func TestZoneTimeControlRefused(t *testing.T) {
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 16}, clock.NewFake(epoch), nopStepper{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := z.SetTime(zone.TimeControl{Paused: true}); !errors.Is(err, zone.ErrNotControllable) {
		t.Fatalf("ordinary loop: %v", err)
	}
}
