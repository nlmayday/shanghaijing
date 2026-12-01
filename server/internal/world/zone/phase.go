package zone

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Phase is one stage of a tick. The order inside a tick is fixed
// (05_technology/01 §4: inputs are processed in a stable order so commits,
// damage, expiries, deaths and derived events replay identically):
// commands, movement, skill timelines, effect expiry, AI, death, sync.
type Phase uint8

// Tick phases in execution order.
const (
	PhaseCommands Phase = iota
	PhaseMovement
	PhaseTimeline
	PhaseEffects
	PhaseAI
	PhaseDeath
	PhaseSync
	phaseCount
)

var phaseNames = [phaseCount]string{"commands", "movement", "timeline", "effects", "ai", "death", "sync"}

// String returns the phase's metric and log name.
func (p Phase) String() string {
	if p < phaseCount {
		return phaseNames[p]
	}
	return "unknown"
}

// Tick identifies one loop iteration. Seq starts at 1 and increases by one
// per tick of a zone; At is the tick's scheduled server time (zone origin +
// Seq × interval, Unix milliseconds, floor), never the wall time the tick
// happened to run, so a replay with the same origin sees the same times.
type Tick struct {
	Seq uint64
	At  num.Millis
}

// Stepper is the world state a zone drives. Every call happens on the zone's
// loop goroutine, which is the only writer of that state (AGENTS.md §4).
//
// Command is called once per queued command in arrival order during
// PhaseCommands; Phase is then called for PhaseMovement through PhaseSync
// in order. The pointer is valid only during the call; the command's
// Envelope belongs to the world after Deliver and may be kept.
type Stepper interface {
	Command(t Tick, cmd *port.Command)
	Phase(t Tick, p Phase)
}

// RunPhases calls s.Phase for PhaseMovement through PhaseSync in order:
// the phases of one tick after its commands. The loop and the offline
// replay of a test range record (P1-A20) both run ticks through it.
func RunPhases(s Stepper, t Tick) {
	for p := PhaseMovement; p < phaseCount; p++ {
		s.Phase(t, p)
	}
}
