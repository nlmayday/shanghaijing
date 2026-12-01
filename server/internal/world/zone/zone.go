// Package zone is the per-map loop (P1-A01): one goroutine per map instance
// runs ticks at world_runtime.tick_hz and is the only writer of that map's
// state (AGENTS.md §4 地图单写者). Other goroutines reach it only through
// the bounded command queue, which never blocks the sender: a full queue is
// refused with WORLD_BUSY (P1-S04, gateway.CommandRouter).
//
// Time comes only from platform/clock. Ticks are paced from the zone's
// origin and their sequence number, and each tick's time (Tick.At) follows
// the clock: it is the scheduled time held within one interval behind the
// clock reading at the tick and never ahead of it (DEC-2026-142③), so the
// same clock readings and the same commands replay to the same output.
package zone

import (
	"context"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Config is a zone's loop configuration.
type Config struct {
	// TickHz is world_runtime.tick_hz (WORLD-RUNTIME-V1).
	TickHz int64
	// QueueCap bounds the command queue: world_runtime.zone_queue_cap
	// (WORLD-RUNTIME-V1, placeholder 1024, DEC-2026-129). At
	// net.ws_max_msgs_per_s = 60 one 20 Hz tick brings at most 3 commands
	// per player, so 1024 slots hold a full tick for about 340 players.
	QueueCap int
	// Controllable gives the loop its own range clock that can pause, step
	// and change speed (test range instances, TR-20; control.go).
	Controllable bool
}

// ConfigFrom builds a Config from the bound WORLD-RUNTIME-V1 set.
func ConfigFrom(rt bind.WorldRuntime) Config {
	return Config{TickHz: rt.TickHz, QueueCap: int(rt.ZoneQueueCap)}
}

// Zone is one map instance's loop.
type Zone struct {
	clk      clock.Clock
	step     Stepper
	census   Census // step as a Census, nil when it does not count
	queue    chan port.Command
	tasks    chan func(Tick)
	interval time.Duration
	// origin paces the ticks: tick n is due at origin + n × interval. With
	// the system clock the comparison uses Go's monotonic reading, so a
	// wall clock step neither stalls nor bursts the loop; when a clock
	// without a monotonic part (a fake clock) goes back, origin moves so the
	// next tick is due at once.
	origin time.Time
	last   time.Time // latest clock reading of the loop
	// originMs is the wall clock anchor of Tick.At, moved whenever the
	// scheduled time leaves [clock − interval, clock].
	originMs int64
	ivMs     int64
	next     uint64       // sequence number of the next tick to run
	cur      port.Command // the command being handed to the stepper
	m        counters
	// ctl is the range clock of a controllable loop (control.go), nil on
	// ordinary maps; lastTick is the latest tick run (paused tasks use it).
	ctl      *rangeClock
	lastTick Tick
}

// New returns a zone whose first tick is due one interval after clk.Now().
func New(cfg Config, clk clock.Clock, s Stepper) (*Zone, error) {
	if cfg.TickHz < 1 || cfg.TickHz > 1000 {
		return nil, fmt.Errorf("zone: tick_hz %d out of range 1..1000", cfg.TickHz)
	}
	if clk == nil || s == nil {
		return nil, fmt.Errorf("zone: nil clock or stepper")
	}
	if cfg.QueueCap < 1 {
		return nil, fmt.Errorf("zone: queue capacity %d, want at least 1", cfg.QueueCap)
	}
	var ctl *rangeClock
	if cfg.Controllable {
		ctl = newRangeClock(clk)
		clk = ctl
	}
	origin := clk.Now()
	census, _ := s.(Census)
	return &Zone{
		ctl:      ctl,
		lastTick: Tick{At: num.Millis(origin.UnixMilli())},
		clk:      clk,
		step:     s,
		census:   census,
		queue:    make(chan port.Command, cfg.QueueCap),
		tasks:    make(chan func(Tick), cfg.QueueCap),
		interval: time.Second / time.Duration(cfg.TickHz),
		origin:   origin,
		last:     origin,
		originMs: origin.UnixMilli(),
		ivMs:     int64(time.Second / time.Duration(cfg.TickHz) / time.Millisecond),
		next:     1,
	}, nil
}

// Interval is the tick interval (1 s / tick_hz).
func (z *Zone) Interval() time.Duration { return z.interval }

// Post queues cmd for the loop. It never blocks: when the queue is full it
// returns an error carrying WORLD_BUSY and the command is not queued. A nil
// error means queued, not processed. Safe for concurrent use.
func (z *Zone) Post(cmd port.Command) error {
	select {
	case z.queue <- cmd:
		return nil
	default:
		z.m.rejected.Add(1)
		return errBusy
	}
}

// Exec queues fn to run on the loop at the start of the next tick, before
// that tick's commands (P1-A16: join, leave, snapshot and GM debug
// commands, which are not player envelopes). Tasks run in arrival order.
// It never blocks: a full task queue is WORLD_BUSY. Safe for concurrent
// use.
func (z *Zone) Exec(fn func(Tick)) error {
	select {
	case z.tasks <- fn:
		return nil
	default:
		z.m.rejected.Add(1)
		return errBusy
	}
}

// errBusy is shared so a refused Post allocates nothing.
var errBusy error = &port.Error{Code: pb.ErrorCode_ERROR_CODE_WORLD_BUSY, Detail: "map command queue full"}

// Pump runs every tick that is due by the clock and returns how many ran.
// Only the loop goroutine may call it (Run does); tests that own the zone
// drive it directly with a fake clock.
func (z *Zone) Pump() int {
	ran := 0
	for {
		start := z.clk.Now()
		if start.Before(z.last) {
			// The clock went back: how much time passed is unknown, so
			// the next tick is due now and pacing resumes from here.
			z.origin = start.Add(-time.Duration(z.next) * z.interval)
		}
		z.last = start
		if start.Before(z.origin.Add(time.Duration(z.next) * z.interval)) {
			break
		}
		z.runTick(start)
		ran++
	}
	if ran > 0 {
		z.m.lag.Store(uint64(ran - 1))
	} else {
		z.pausedTasks()
	}
	return ran
}

// runTick runs tick z.next: commands queued before it began, then the fixed
// phases. Commands that arrive during the tick wait for the next one, so
// the batch a tick sees is fixed when it starts.
func (z *Zone) runTick(start time.Time) {
	t := Tick{Seq: z.next, At: z.tickAt(z.next, start.UnixMilli())}
	z.next++
	z.lastTick = t
	for n := len(z.tasks); n > 0; n-- {
		(<-z.tasks)(t)
	}
	for n := len(z.queue); n > 0; n-- {
		// One reused slot, so handing the command over does not move it
		// to the heap; the stepper must not keep the pointer.
		z.cur = <-z.queue
		z.step.Command(t, &z.cur)
	}
	z.cur = port.Command{}
	RunPhases(z.step, t)
	z.record(z.clk.Now().Sub(start), t)
}

// record updates the tick metrics; a tick longer than the interval is a
// backlog (overrun).
func (z *Zone) record(d time.Duration, t Tick) {
	if z.census != nil {
		players, monsters := z.census.Population()
		z.m.players.Store(int64(players))
		z.m.monsters.Store(int64(monsters))
	}
	z.m.hist[bucketOf(d)].Add(1)
	z.m.lastAt.Store(int64(t.At))
	z.m.ticks.Add(1)
	z.m.lastNs.Store(int64(d))
	if int64(d) > z.m.maxNs.Load() {
		z.m.maxNs.Store(int64(d))
	}
	if d > z.interval {
		z.m.overruns.Add(1)
	}
}

// tickAt is tick seq's time in Unix milliseconds: its scheduled time
// (floor) held within [nowMs − interval, nowMs]. A catch-up runs the
// sequence ahead while At stays at the clock; when the scheduled time is
// clamped the anchor moves with it, so later ticks follow the clock again
// (DEC-2026-142③: no drift between world time and the platform clock).
func (z *Zone) tickAt(seq uint64, nowMs int64) num.Millis {
	at := z.originMs + int64(time.Duration(seq)*z.interval/time.Millisecond)
	if at > nowMs {
		z.originMs -= at - nowMs
		at = nowMs
	} else if lo := nowMs - z.ivMs; at < lo {
		z.originMs += lo - at
		at = lo
	}
	return num.Millis(at)
}

// Run calls Pump on every wake until ctx is done. wake is a ticker channel
// in production (RunTicker) and a test-controlled channel in tests; its
// values are ignored, the clock decides which ticks are due.
func (z *Zone) Run(ctx context.Context, wake <-chan time.Time) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wake:
			z.Pump()
		}
	}
}

// RunTicker runs the loop woken by a real ticker at the tick interval.
func (z *Zone) RunTicker(ctx context.Context) error {
	t := time.NewTicker(z.interval)
	defer t.Stop()
	return z.Run(ctx, t.C)
}

// Metrics returns the current loop metrics. Safe for concurrent use.
func (z *Zone) Metrics() Metrics {
	m := z.m.snapshot()
	m.QueueLen, m.QueueCap = len(z.queue), cap(z.queue)
	return m
}
