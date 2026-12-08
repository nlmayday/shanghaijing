package status

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Tick is one tick due: a copy of the instance with Ticked at that tick,
// and the tick's number K (1-based).
type Tick struct {
	X Instance
	K int
}

// Due is what one Update found due, in container order: damage-over-time
// ticks to land through the damage pipeline, handler ticks (OnTick),
// timed heal ticks (Regens) and the instances that ended by expiry
// (handler ones get OnExpire EXPIRE).
// The caller keeps one Due and passes it to every Update; its slices are
// reused.
type Due struct {
	Dots     []Tick
	Handlers []Tick
	Regens   []Tick
	Ended    []Instance
}

// Update advances the container to now (the effect phase; hot path, no
// allocation once out's buffers have grown): damage over time reports
// every tick due by now (05 §8: the first one interval after application,
// floor(duration ÷ interval) in all) and ends after its last tick; timed
// handler effects report their ticks; instances whose absolute expiry has
// passed end; expired shields go; expired held instances go silently and
// the next strongest source takes over an ended HIGHEST status (held.go).
// It reports whether Effects changed.
func (c *Container) Update(now num.Millis, out *Due) bool {
	out.Dots, out.Handlers, out.Regens, out.Ended = out.Dots[:0], out.Handlers[:0], out.Regens[:0], out.Ended[:0]
	c.expireShields(now)
	changed := false
	kept := c.Effects[:0]
	for i := range c.Effects {
		x := c.Effects[i]
		if x.Periodic {
			for n := x.Dot.TicksUntil(now); x.Ticked < n; {
				x.Ticked++
				out.Dots = append(out.Dots, Tick{X: x, K: int(x.Ticked)})
			}
			if x.Ticked < x.Dot.TotalTicks() {
				kept = append(kept, x)
			} else {
				changed = true
			}
			continue
		}
		for k := handlerTicksDue(&x, now); x.Ticked < k; {
			x.Ticked++
			if x.Regen.On {
				out.Regens = append(out.Regens, Tick{X: x, K: int(x.Ticked)})
			} else {
				out.Handlers = append(out.Handlers, Tick{X: x, K: int(x.Ticked)})
			}
		}
		if x.ExpiresAt > 0 && combat.Expired(x.ExpiresAt, now) {
			changed = true
			out.Ended = append(out.Ended, x)
			continue
		}
		kept = append(kept, x)
	}
	clear(c.Effects[len(kept):])
	c.Effects = kept
	return c.updateHeld(now) || changed
}

// handlerTicksDue is how many ticks a timed handler effect or timed heal
// has due by now.
func handlerTicksDue(x *Instance, now num.Millis) int64 {
	if (x.Handler == "" && !x.Regen.On) || x.Interval <= 0 {
		return 0
	}
	end := now
	if x.ExpiresAt > 0 {
		end = min(end, x.ExpiresAt)
	}
	if end < x.AppliedAt {
		return 0
	}
	return int64(end-x.AppliedAt) / int64(x.Interval)
}

// expireShields removes the shields whose absolute expiry has passed
// (§6.2 "到时"; a zero expiry never ends by time), in place.
func (c *Container) expireShields(now num.Millis) {
	if len(c.Shields) == 0 {
		return
	}
	kept := c.Shields[:0]
	for _, s := range c.Shields {
		if s.ExpiresAt > 0 && combat.Expired(s.ExpiresAt, now) {
			continue
		}
		kept = append(kept, s)
	}
	clear(c.Shields[len(kept):])
	c.Shields = kept
}
