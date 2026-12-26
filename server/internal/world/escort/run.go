package escort

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// End is how an escort ended (None: it goes on).
type End uint8

// Escort ends.
const (
	None End = iota
	// Success: the last checkpoint was reached.
	Success
	// Abandoned: the escorter stayed away from the radius for
	// abandon_after_ms.
	Abandoned
	// LeftMap: the escorter left the map (a disconnect too).
	LeftMap
	// Died: the escorter died.
	Died
	// ObjectiveGone: the escorter no longer waits for the escort's event.
	ObjectiveGone
)

// Run is one escort in progress: the checkpoints reached, whether the NPC
// waits for its escorter, and the stuck and away clocks. Only the map
// loop touches it.
type Run struct {
	Route Route
	Start geom.Pt
	// Reached is the count of checkpoints reached this run.
	Reached int
	// Waiting: the escorter was away for wait_after_ms; the NPC stands.
	Waiting bool

	away      bool
	awaySince num.Millis
	stuckFrom num.Millis
	stuckAt   geom.Pt
}

// NewRun starts route from start (the NPC's stand) at now.
func NewRun(route Route, start geom.Pt, now num.Millis) *Run {
	return &Run{Route: route, Start: start, stuckFrom: now, stuckAt: start}
}

// Observation is the world this tick as the loop sees it.
type Observation struct {
	Now      num.Millis
	Escort   geom.Pt // the escort NPC
	Escorter geom.Pt
	// Present: the escorter is on the map, alive and still waits for the
	// escort's event; otherwise Why says which is not so (LeftMap, Died or
	// ObjectiveGone; None reads as LeftMap).
	Present bool
	Why     End
}

// Verdict is what one step decided.
type Verdict struct {
	// Arrived: a new checkpoint was reached (Reached, 1-based, is it).
	Arrived bool
	// End is set when the escort is over.
	End End
	// Halt: the NPC stops and waits from now on.
	Halt bool
	// Unstick: the NPC goes back to Back() at once.
	Unstick bool
}

// Target is the checkpoint the NPC walks to.
func (r *Run) Target() geom.Pt {
	return r.Route.Points[min(r.Reached, len(r.Route.Points)-1)].Center
}

// Back is where a stuck NPC goes: the last checkpoint reached, or the
// start before any.
func (r *Run) Back() geom.Pt {
	if r.Reached == 0 {
		return r.Start
	}
	return r.Route.Points[r.Reached-1].Center
}

// Step judges observation o.
func (r *Run) Step(o Observation) Verdict {
	if !o.Present {
		if o.Why == None {
			return Verdict{End: LeftMap}
		}
		return Verdict{End: o.Why}
	}
	if p := r.Route.Points[r.Reached]; within(o.Escort, p.Center, p.Radius) {
		r.Reached++
		r.resetStuck(o.Now, o.Escort)
		v := Verdict{Arrived: true}
		if r.Reached == len(r.Route.Points) {
			v.End = Success
		}
		return v
	}
	var v Verdict
	if v.End = r.distance(o, &v); v.End != None {
		return v
	}
	if !r.Waiting && o.Now-r.stuckFrom >= r.Route.StuckWindow {
		// Stuck: less than StuckMin from where the window began.
		v.Unstick = within(o.Escort, r.stuckAt, r.Route.StuckMin-1)
		at := o.Escort
		if v.Unstick {
			at = r.Back()
		}
		r.resetStuck(o.Now, at)
	}
	return v
}

// distance applies the escorter's distance: away for WaitAfter halts,
// for AbandonAfter ends; back within the radius resumes.
func (r *Run) distance(o Observation, v *Verdict) End {
	if within(o.Escorter, o.Escort, r.Route.Radius) {
		r.away = false
		if r.Waiting {
			r.Waiting = false
			r.resetStuck(o.Now, o.Escort)
		}
		return None
	}
	if !r.away {
		r.away, r.awaySince = true, o.Now
	}
	out := o.Now - r.awaySince
	if out >= r.Route.AbandonAfter {
		return Abandoned
	}
	if out >= r.Route.WaitAfter && !r.Waiting {
		r.Waiting, v.Halt = true, true
	}
	return None
}

// Resume starts the run after the first committed checkpoints (the quest
// objective's count, 总指挥 2026-12-26), at most all but the last, so at
// least the final leg is walked; it returns where the NPC starts (Back()).
func (r *Run) Resume(committed int64, now num.Millis) geom.Pt {
	r.Reached = int(min(max(committed, 0), int64(len(r.Route.Points)-1)))
	r.resetStuck(now, r.Back())
	return r.Back()
}

// AbandonAt is when the escort ends if its escorter stays away: 0 while
// the escorter is within the radius.
func (r *Run) AbandonAt() num.Millis {
	if !r.away {
		return 0
	}
	return r.awaySince + r.Route.AbandonAfter
}

func (r *Run) resetStuck(now num.Millis, at geom.Pt) {
	r.stuckFrom, r.stuckAt = now, at
}

// within reports whether a and b are at most d apart.
func within(a, b geom.Pt, d num.Millimetres) bool {
	return geom.Dist2(a, b) <= int64(d)*int64(d)
}
