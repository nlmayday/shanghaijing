package zone_test

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// DEC-2026-142③: world time follows the platform clock on every tick. A
// catch-up may run the sequence ahead, but Tick.At never runs ahead of the
// clock and never trails it by more than one tick interval.

// clockProbe records, for every tick, its Tick.At and the clock reading
// when the tick ran.
type clockProbe struct {
	clk   clock.Clock
	at    []num.Millis
	now   []num.Millis
	seqs  []uint64
	onRun func(t zone.Tick, now num.Millis)
}

func (p *clockProbe) Command(zone.Tick, *port.Command) {}

func (p *clockProbe) Phase(t zone.Tick, ph zone.Phase) {
	if ph != zone.PhaseMovement {
		return
	}
	now := num.Millis(p.clk.Now().UnixMilli())
	p.at, p.now, p.seqs = append(p.at, t.At), append(p.now, now), append(p.seqs, t.Seq)
	if p.onRun != nil {
		p.onRun(t, now)
	}
}

func newProbeZone(t *testing.T) (*zone.Zone, *clock.Fake, *clockProbe) {
	t.Helper()
	clk := clock.NewFake(epoch)
	p := &clockProbe{clk: clk}
	z, err := zone.New(zone.ConfigFrom(formalRuntime(t)), clk, p)
	if err != nil {
		t.Fatal(err)
	}
	return z, clk, p
}

// checkBounded fails when a tick's At is ahead of the clock or trails it
// by more than one interval.
func checkBounded(t *testing.T, z *zone.Zone, p *clockProbe) {
	t.Helper()
	iv := num.Millis(z.Interval() / time.Millisecond)
	for i := range p.at {
		if p.at[i] > p.now[i] {
			t.Fatalf("tick %d: At %d ahead of clock %d by %d ms", p.seqs[i], p.at[i], p.now[i], p.at[i]-p.now[i])
		}
		if p.now[i]-p.at[i] > iv {
			t.Fatalf("tick %d: At %d trails clock %d by %d ms, more than one interval (%d ms)",
				p.seqs[i], p.at[i], p.now[i], p.now[i]-p.at[i], iv)
		}
	}
}

// A loop that stalls and then catches up runs every due tick (sequence
// numbers consecutive, none skipped) while each tick's At stays within one
// interval of the clock and never ahead of it.
func TestCatchUpTickAtBoundedByClock(t *testing.T) {
	z, clk, p := newProbeZone(t)
	clk.Advance(z.Interval())
	z.Pump()
	clk.Advance(10*z.Interval() + z.Interval()/2) // the loop stalled for 10.5 intervals
	if n := z.Pump(); n != 10 {
		t.Fatalf("catch-up ran %d ticks, want 10", n)
	}
	for i, s := range p.seqs {
		if s != uint64(i+1) {
			t.Fatalf("tick %d has seq %d", i, s)
		}
	}
	checkBounded(t, z, p)
	for i := 1; i < len(p.at); i++ {
		if p.at[i] < p.at[i-1] {
			t.Fatalf("At went back within a catch-up: %d then %d", p.at[i-1], p.at[i])
		}
	}
}

// stepBackEvery is how often the drift test steps the clock back and by
// how much: the dev host's VM clock runs about 0.7% fast and
// systemd-timesyncd pulls its wall clock back (DEC-2026-142③ measurement).
const (
	stepBackEvery = 32 * time.Second
	stepBackBy    = 220 * time.Millisecond
)

// Ten minutes on a clock that is stepped back every 32 s: the loop keeps
// one tick per wake (no stall after a step), every At stays within one
// interval of the clock and never ahead of it, and nothing accumulates.
func TestClockStepBackKeepsTickingNeverAhead(t *testing.T) {
	z, clk, p := newProbeZone(t)
	wakes := int((10 * time.Minute) / z.Interval())
	sinceStep := time.Duration(0)
	for i := 0; i < wakes; i++ {
		clk.Advance(z.Interval())
		sinceStep += z.Interval()
		if sinceStep >= stepBackEvery {
			clk.Advance(-stepBackBy)
			sinceStep = 0
		}
		if n := z.Pump(); n != 1 {
			t.Fatalf("wake %d (clock %d): pump ran %d ticks, want 1", i+1, clk.Now().UnixMilli(), n)
		}
	}
	checkBounded(t, z, p)
}

// expiry is one absolute deadline set on the first tick (cooldown ready
// time, respawn time, protection end) and the clock reading of the first
// tick whose At reached it.
type expiry struct {
	name  string
	after time.Duration
	at    num.Millis
	fired num.Millis
}

// Absolute deadlines (AGENTS.md §4: 到期类计时存绝对到期时间戳) fire on the
// first tick whose At reaches them; with stalls and clock step-backs in
// between, that tick runs when the clock has reached the deadline and at
// most one interval after the clock first passed it.
func TestAbsoluteDeadlinesDoNotDrift(t *testing.T) {
	z, clk, p := newProbeZone(t)
	exp := []*expiry{
		{name: "cooldown", after: 10 * time.Second},
		{name: "respawn", after: 47 * time.Second},
		{name: "protection", after: 5 * time.Minute},
	}
	passed := map[string]num.Millis{} // clock when it first reached the deadline
	p.onRun = func(tk zone.Tick, now num.Millis) {
		for _, e := range exp {
			if tk.Seq == 1 {
				e.at = tk.At + num.Millis(e.after/time.Millisecond)
			}
			if e.fired == 0 && tk.Seq > 1 && tk.At >= e.at {
				e.fired = now
			}
		}
	}
	sinceStep := time.Duration(0)
	for i := 0; i < int((6*time.Minute)/z.Interval()); i++ {
		d := z.Interval()
		if i%997 == 500 {
			d = 7 * z.Interval() // a stall, caught up on the next wake
		}
		clk.Advance(d)
		sinceStep += d
		if sinceStep >= stepBackEvery {
			clk.Advance(-stepBackBy)
			sinceStep = 0
		}
		now := num.Millis(clk.Now().UnixMilli())
		for _, e := range exp {
			if _, ok := passed[e.name]; !ok && e.at > 0 && now >= e.at {
				passed[e.name] = now
			}
		}
		z.Pump()
	}
	iv := num.Millis(z.Interval() / time.Millisecond)
	for _, e := range exp {
		if e.fired == 0 {
			t.Fatalf("%s (deadline %d) never fired", e.name, e.at)
		}
		if e.fired < e.at {
			t.Errorf("%s fired at clock %d, before its deadline %d", e.name, e.fired, e.at)
		}
		if e.fired-passed[e.name] > iv {
			t.Errorf("%s fired at clock %d, %d ms after the clock reached it (%d)", e.name, e.fired, e.fired-passed[e.name], passed[e.name])
		}
	}
	checkBounded(t, z, p)
}
