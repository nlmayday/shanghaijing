package zone

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Time control of a test range loop (TR-20, P1-A20). A controllable loop
// reads its own range clock instead of the platform clock: the range clock
// follows the platform clock scaled by the speed, holds still while paused
// and moves by whole tick intervals on a step. Ticks stay paced by the
// range clock, so a paused range runs no tick (player commands wait in the
// queue) and a resumed one continues from the paused time without a burst.
// GM tasks still run while paused, on the latest tick. Ordinary maps have
// no range clock and refuse every control.

var (
	// ErrNotControllable: the loop is not a test range loop.
	ErrNotControllable = errors.New("zone: loop takes no time control")
	// ErrTimeControl: a speed outside the tool range or a step while
	// running.
	ErrTimeControl = errors.New("zone: invalid time control")
)

// Speed range of a range clock in basis points (10000 = 1×). A tool range,
// not a gameplay value: below 0.1× a tick takes over half a second of wall
// time, above 8× a 20 Hz loop runs 160 ticks a second and stops being
// watchable.
const (
	MinSpeedBps = 1_000
	MaxSpeedBps = 80_000
	normalSpeed = num.BPSScale
)

// TimeControl is a time control request: pause or run, a step of whole
// ticks while paused, and a speed (0 keeps the current one).
type TimeControl struct {
	Paused    bool
	StepTicks uint32
	SpeedBps  int64
}

// TimeState is a range clock's state after a control.
type TimeState struct {
	Paused   bool
	SpeedBps int64
	// Now is the range clock's time.
	Now time.Time
}

// rangeClock is the scaled, pausable clock of a controllable loop. Control
// calls come from other goroutines, so it holds a mutex; ordinary loops do
// not have one.
type rangeClock struct {
	base   clock.Clock
	mu     sync.Mutex
	paused bool
	speed  int64
	// at is the range time at the platform reading from.
	at, from time.Time
}

func newRangeClock(base clock.Clock) *rangeClock {
	now := base.Now()
	return &rangeClock{base: base, speed: normalSpeed, at: now, from: now}
}

// Now implements clock.Clock.
func (c *rangeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.read(c.base.Now())
}

// read is the range time at platform reading r (mu held).
func (c *rangeClock) read(r time.Time) time.Time {
	if c.paused {
		return c.at
	}
	d := r.Sub(c.from)
	scaled := d/normalSpeed*time.Duration(c.speed) + d%normalSpeed*time.Duration(c.speed)/normalSpeed
	return c.at.Add(scaled)
}

func (c *rangeClock) isPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paused
}

// set applies ctl; a step moves a paused clock by step × interval.
func (c *rangeClock) set(ctl TimeControl, interval time.Duration) (TimeState, error) {
	switch {
	case ctl.SpeedBps != 0 && (ctl.SpeedBps < MinSpeedBps || ctl.SpeedBps > MaxSpeedBps):
		return TimeState{}, fmt.Errorf("%w: speed %d bps outside [%d, %d]", ErrTimeControl, ctl.SpeedBps, MinSpeedBps, MaxSpeedBps)
	case ctl.StepTicks > 0 && !ctl.Paused:
		return TimeState{}, fmt.Errorf("%w: a step needs a paused range", ErrTimeControl)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.base.Now()
	c.at, c.from = c.read(r), r
	c.paused = ctl.Paused
	if ctl.SpeedBps != 0 {
		c.speed = ctl.SpeedBps
	}
	c.at = c.at.Add(time.Duration(ctl.StepTicks) * interval)
	return TimeState{Paused: c.paused, SpeedBps: c.speed, Now: c.at}, nil
}

// SetTime applies a time control to a controllable loop. Safe for
// concurrent use; the next Pump runs whatever ticks the range clock makes
// due.
func (z *Zone) SetTime(c TimeControl) (TimeState, error) {
	if z.ctl == nil {
		return TimeState{}, ErrNotControllable
	}
	return z.ctl.set(c, z.interval)
}

// Controllable reports whether the loop runs on a range clock.
func (z *Zone) Controllable() bool { return z.ctl != nil }

// pausedTasks runs the queued tasks of a paused loop on its latest tick,
// so GM commands keep working while the world stands still.
func (z *Zone) pausedTasks() {
	if z.ctl == nil || len(z.tasks) == 0 || !z.ctl.isPaused() {
		return
	}
	for n := len(z.tasks); n > 0; n-- {
		(<-z.tasks)(z.lastTick)
	}
}
