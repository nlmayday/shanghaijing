package zone_test

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

func newZone(t *testing.T, queueCap int, s zone.Stepper) (*zone.Zone, *clock.Fake) {
	t.Helper()
	clk := clock.NewFake(epoch)
	cfg := zone.ConfigFrom(formalRuntime(t))
	if queueCap > 0 {
		cfg.QueueCap = queueCap
	}
	z, err := zone.New(cfg, clk, s)
	if err != nil {
		t.Fatal(err)
	}
	return z, clk
}

// P1-A01 测试先行 1: the fake clock advances 100 intervals, the loop runs
// exactly 100 ticks with consecutive sequence numbers; the frequency comes
// from world_runtime.tick_hz.
func TestHundredTicksOnFakeClock(t *testing.T) {
	rt := formalRuntime(t)
	r := &recorder{}
	z, clk := newZone(t, 0, r)
	if want := time.Second / time.Duration(rt.TickHz); z.Interval() != want {
		t.Fatalf("interval %v, want %v (tick_hz %d)", z.Interval(), want, rt.TickHz)
	}
	if n := z.Pump(); n != 0 {
		t.Fatalf("pump before first interval ran %d ticks", n)
	}
	for i := 0; i < 100; i++ {
		clk.Advance(z.Interval())
		if n := z.Pump(); n != 1 {
			t.Fatalf("advance %d: pump ran %d ticks, want 1", i+1, n)
		}
	}
	if len(r.ticks) != 100 {
		t.Fatalf("ran %d ticks, want 100", len(r.ticks))
	}
	for i, tk := range r.ticks {
		seq := uint64(i + 1)
		at := num.Millis(epoch.UnixMilli()) + num.Millis(seq)*num.Millis(z.Interval()/time.Millisecond)
		if tk.Seq != seq || tk.At != at {
			t.Fatalf("tick %d = %+v, want seq %d at %d", i, tk, seq, at)
		}
	}
	if m := z.Metrics(); m.Ticks != 100 || m.Overruns != 0 || m.Lag != 0 {
		t.Fatalf("metrics %+v", m)
	}
}

// A late wake runs every due tick, none skipped and none doubled.
func TestPumpCatchesUpDueTicks(t *testing.T) {
	r := &recorder{}
	z, clk := newZone(t, 0, r)
	clk.Advance(5*z.Interval() + z.Interval()/2)
	if n := z.Pump(); n != 5 {
		t.Fatalf("pump ran %d, want 5", n)
	}
	if n := z.Pump(); n != 0 {
		t.Fatalf("second pump ran %d, want 0", n)
	}
	for i, tk := range r.ticks {
		if tk.Seq != uint64(i+1) {
			t.Fatalf("tick %d seq %d", i, tk.Seq)
		}
	}
}

// chain folds one character's commands in processing order.
func chain(cmds []port.Command) map[port.CharacterID]uint64 {
	out := map[port.CharacterID]uint64{}
	for _, c := range cmds {
		out[c.Character] = out[c.Character]*1000003 + c.Envelope.GetSeq()
	}
	return out
}

// P1-A01 测试先行 2: two goroutines post 1000 commands concurrently while the
// loop runs; every command is processed once, each sender's commands in the
// order sent, and the result equals single-goroutine sequential delivery.
func TestConcurrentPostsMatchSequential(t *testing.T) {
	const perSender = 500
	conc := &recorder{}
	z, clk := newZone(t, 2*perSender, conc)
	wake := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- z.Run(ctx, wake) }()

	var wg sync.WaitGroup
	for _, c := range []port.CharacterID{1, 2} {
		wg.Add(1)
		go func(c port.CharacterID) {
			defer wg.Done()
			for s := uint64(1); s <= perSender; s++ {
				if err := z.Post(cmd(c, s)); err != nil {
					t.Errorf("post %d/%d: %v", c, s, err)
					return
				}
			}
		}(c)
	}
	sent := make(chan struct{})
	go func() { wg.Wait(); close(sent) }()
	drive := func() { clk.Advance(z.Interval()); wake <- time.Time{} }
	for waiting := true; waiting; {
		drive()
		select {
		case <-sent:
			waiting = false
		default:
		}
	}
	for z.Metrics().QueueLen > 0 {
		drive()
	}
	drive() // the previous Pump has finished once this wake is received
	cancel()
	<-done

	seq := &recorder{}
	zs, sclk := newZone(t, 2*perSender, seq)
	for _, c := range []port.CharacterID{1, 2} {
		for s := uint64(1); s <= perSender; s++ {
			if err := zs.Post(cmd(c, s)); err != nil {
				t.Fatal(err)
			}
		}
	}
	sclk.Advance(zs.Interval())
	zs.Pump()
	if len(conc.cmds) != 2*perSender {
		t.Fatalf("processed %d commands, want %d", len(conc.cmds), 2*perSender)
	}
	got, want := chain(conc.cmds), chain(seq.cmds)
	if got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("concurrent result %v, sequential %v", got, want)
	}
}

// P1-A01 测试先行 3: within one tick the order is commands, movement,
// timeline, effects, AI, death, sync; the same input replayed twice yields
// byte-identical output.
func TestPhaseOrderAndReplay(t *testing.T) {
	play := func() []byte {
		r := &recorder{}
		z, clk := newZone(t, 0, r)
		for tick := 0; tick < 5; tick++ {
			for c := port.CharacterID(1); c <= 3; c++ {
				if err := z.Post(cmd(c, uint64(tick*10)+uint64(c))); err != nil {
					t.Fatal(err)
				}
			}
			clk.Advance(z.Interval())
			z.Pump()
		}
		return r.log
	}
	a, b := play(), play()
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatalf("replay differs or empty: %d vs %d bytes", len(a), len(b))
	}
	r := &recorder{}
	z, clk := newZone(t, 0, r)
	_ = z.Post(cmd(7, 1))
	_ = z.Post(cmd(8, 2))
	clk.Advance(z.Interval())
	z.Pump()
	want := []zone.Phase{zone.PhaseCommands, zone.PhaseCommands, zone.PhaseMovement, zone.PhaseTimeline,
		zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync}
	const rec = 33
	if len(r.log) != len(want)*rec {
		t.Fatalf("one tick wrote %d records, want %d", len(r.log)/rec, len(want))
	}
	for i, p := range want {
		if got := zone.Phase(r.log[i*rec+16]); got != p {
			t.Fatalf("record %d phase %v, want %v", i, got, p)
		}
	}
	if r.cmds[0].Character != 7 || r.cmds[1].Character != 8 {
		t.Fatalf("commands out of arrival order: %v", r.cmds)
	}
}

// P1-A01 测试先行 4: a tick that takes longer than one interval records the
// backlog and drops no command.
func TestOverrunRecordsBacklogKeepsCommands(t *testing.T) {
	r := &recorder{}
	z, clk := newZone(t, 0, r)
	r.hook = func(tk zone.Tick, p zone.Phase) {
		if tk.Seq == 2 && p == zone.PhaseAI {
			clk.Advance(3 * z.Interval())
			for i := uint64(0); i < 10; i++ {
				_ = z.Post(cmd(2, 100+i)) // arrives mid-tick: next tick
			}
		}
	}
	for i := uint64(0); i < 10; i++ {
		_ = z.Post(cmd(1, i))
	}
	clk.Advance(2 * z.Interval())
	z.Pump()
	m := z.Metrics()
	if m.Overruns != 1 {
		t.Fatalf("overruns %d, want 1 (%+v)", m.Overruns, m)
	}
	if m.Lag == 0 || m.MaxTick < 3*z.Interval() {
		t.Fatalf("backlog not recorded: %+v", m)
	}
	if len(r.cmds) != 20 {
		t.Fatalf("processed %d commands, want 20", len(r.cmds))
	}
	for i, tk := range r.ticks {
		if tk.Seq != uint64(i+1) {
			t.Fatalf("tick %d seq %d", i, tk.Seq)
		}
	}
}

// A full queue refuses with WORLD_BUSY without blocking the sender.
func TestFullQueueIsBusy(t *testing.T) {
	z, clk := newZone(t, 2, &recorder{})
	for i := uint64(0); i < 2; i++ {
		if err := z.Post(cmd(1, i)); err != nil {
			t.Fatal(err)
		}
	}
	err := z.Post(cmd(1, 9))
	if port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("full queue: %v, want WORLD_BUSY", err)
	}
	if m := z.Metrics(); m.Rejected != 1 || m.QueueLen != 2 || m.QueueCap != 2 {
		t.Fatalf("metrics %+v", m)
	}
	clk.Advance(z.Interval())
	z.Pump()
	if err := z.Post(cmd(1, 10)); err != nil {
		t.Fatalf("after drain: %v", err)
	}
}

// DEC-2026-129②: the queue capacity comes from WORLD-RUNTIME-V1
// (world_runtime.zone_queue_cap), not a code constant.
func TestQueueCapFromConfig(t *testing.T) {
	rt := formalRuntime(t)
	rt.ZoneQueueCap = 7
	z, err := zone.New(zone.ConfigFrom(rt), clock.NewFake(epoch), nopStepper{})
	if err != nil {
		t.Fatal(err)
	}
	if m := z.Metrics(); m.QueueCap != 7 {
		t.Fatalf("queue capacity %d, want 7 from world_runtime.zone_queue_cap", m.QueueCap)
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	clk := clock.NewFake(epoch)
	for _, cfg := range []zone.Config{{TickHz: 0, QueueCap: 8}, {TickHz: 20, QueueCap: -1}, {TickHz: 20}} {
		if _, err := zone.New(cfg, clk, nopStepper{}); err == nil {
			t.Fatalf("config %+v accepted", cfg)
		}
	}
	if _, err := zone.New(zone.Config{TickHz: 20, QueueCap: 8}, nil, nopStepper{}); err == nil {
		t.Fatal("nil clock accepted")
	}
}
