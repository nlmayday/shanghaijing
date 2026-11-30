// Package zone is the per-map loop (P1-A01): one goroutine per map instance
// runs ticks at world_runtime.tick_hz and is the only writer of that map's
// state (AGENTS.md §4 地图单写者). Other goroutines reach it only through
// the bounded command queue, which never blocks the sender: a full queue is
// refused with WORLD_BUSY (P1-S04, gateway.CommandRouter).
//
// Time comes only from platform/clock. A tick's scheduled time is derived
// from the zone's origin and its sequence number, so the same origin and
// the same commands replay to the same output.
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

// DefaultQueueCap is the command queue capacity per map loop. It is an
// engineering bound, not a gameplay value: at net.ws_max_msgs_per_s = 60
// per connection one tick (20 Hz) brings at most 3 commands per player, so
// 1024 slots hold a full tick for about 340 players, above a P1 map's load.
// Recorded in the P1 contract-change table; move it to WORLD-RUNTIME-V1 if
// load tests need it tunable.
const DefaultQueueCap = 1024

// Config is a zone's loop configuration.
type Config struct {
	// TickHz is world_runtime.tick_hz (WORLD-RUNTIME-V1).
	TickHz int64
	// QueueCap bounds the command queue; 0 means DefaultQueueCap.
	QueueCap int
}

// ConfigFrom builds a Config from the bound WORLD-RUNTIME-V1 set.
func ConfigFrom(rt bind.WorldRuntime) Config {
	return Config{TickHz: rt.TickHz, QueueCap: DefaultQueueCap}
}

// Zone is one map instance's loop.
type Zone struct {
	clk      clock.Clock
	step     Stepper
	queue    chan port.Command
	interval time.Duration
	origin   time.Time
	originMs int64
	next     uint64 // sequence number of the next tick to run
	m        counters
}

// New returns a zone whose first tick is due one interval after clk.Now().
func New(cfg Config, clk clock.Clock, s Stepper) (*Zone, error) {
	if cfg.TickHz < 1 || cfg.TickHz > 1000 {
		return nil, fmt.Errorf("zone: tick_hz %d out of range 1..1000", cfg.TickHz)
	}
	if clk == nil || s == nil {
		return nil, fmt.Errorf("zone: nil clock or stepper")
	}
	if cfg.QueueCap < 0 {
		return nil, fmt.Errorf("zone: queue capacity %d", cfg.QueueCap)
	}
	if cfg.QueueCap == 0 {
		cfg.QueueCap = DefaultQueueCap
	}
	origin := clk.Now()
	return &Zone{
		clk:      clk,
		step:     s,
		queue:    make(chan port.Command, cfg.QueueCap),
		interval: time.Second / time.Duration(cfg.TickHz),
		origin:   origin,
		originMs: origin.UnixMilli(),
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

// errBusy is shared so a refused Post allocates nothing.
var errBusy error = &port.Error{Code: pb.ErrorCode_ERROR_CODE_WORLD_BUSY, Detail: "map command queue full"}

// Pump runs every tick that is due by the clock and returns how many ran.
// Only the loop goroutine may call it (Run does); tests that own the zone
// drive it directly with a fake clock.
func (z *Zone) Pump() int {
	ran := 0
	for {
		start := z.clk.Now()
		if start.Before(z.origin.Add(time.Duration(z.next) * z.interval)) {
			break
		}
		z.runTick(start)
		ran++
	}
	if ran > 0 {
		z.m.lag.Store(uint64(ran - 1))
	}
	return ran
}

// runTick runs tick z.next: commands queued before it began, then the fixed
// phases. Commands that arrive during the tick wait for the next one, so
// the batch a tick sees is fixed when it starts.
func (z *Zone) runTick(start time.Time) {
	t := Tick{Seq: z.next, At: z.tickAt(z.next)}
	z.next++
	for n := len(z.queue); n > 0; n-- {
		cmd := <-z.queue
		z.step.Command(t, &cmd)
	}
	for p := PhaseMovement; p < phaseCount; p++ {
		z.step.Phase(t, p)
	}
	z.record(z.clk.Now().Sub(start))
}

// record updates the tick metrics; a tick longer than the interval is a
// backlog (overrun).
func (z *Zone) record(d time.Duration) {
	z.m.ticks.Add(1)
	z.m.lastNs.Store(int64(d))
	if int64(d) > z.m.maxNs.Load() {
		z.m.maxNs.Store(int64(d))
	}
	if d > z.interval {
		z.m.overruns.Add(1)
	}
}

// tickAt is tick seq's scheduled time in Unix milliseconds (floor).
func (z *Zone) tickAt(seq uint64) num.Millis {
	return num.Millis(z.originMs + int64(time.Duration(seq)*z.interval/time.Millisecond))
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
	return Metrics{
		Ticks:    z.m.ticks.Load(),
		LastTick: time.Duration(z.m.lastNs.Load()),
		MaxTick:  time.Duration(z.m.maxNs.Load()),
		QueueLen: len(z.queue),
		QueueCap: cap(z.queue),
		Overruns: z.m.overruns.Load(),
		Lag:      z.m.lag.Load(),
		Rejected: z.m.rejected.Load(),
	}
}
