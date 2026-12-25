package tutorial

import (
	"strconv"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Events (06_data/03 §3; registered in telemetry/events.yaml). The design's
// dedup keys are char+version+step(+attempt): every event carries the
// attempt, and its root event names the character, flow and attempt.
const (
	EventStarted   = "tutorial.step.started"
	EventCompleted = "tutorial.step.completed"
	EventSkipped   = "tutorial.step.skipped"
)

// Skip reasons (tutorial.step.skipped skip_reason).
const (
	reasonSkipAll    = "SKIP_ALL"
	reasonItemSkip   = "ITEM_SKIP"
	reasonReplayExit = "REPLAY_EXIT"
)

func event(name string, r tutorialdb.Row, now time.Time, f ...telemetry.Field) telemetry.Event {
	root := "tutorial:" + strconv.FormatInt(r.Character, 10) + ":" + r.Tutorial + ":" + strconv.Itoa(r.Attempt)
	fields := append([]telemetry.Field{telemetry.String("tutorial_id", r.Tutorial), telemetry.Int("attempt", int64(r.Attempt))}, f...)
	return telemetry.Event{Name: name, Class: telemetry.ClassDomain, OccurredUnixMs: now.UnixMilli(), Character: r.Character,
		Account: r.Account, RootEventID: root, Fields: fields}
}

// startedEvent: row r entered its current step s.
func startedEvent(r tutorialdb.Row, s Step, now time.Time) telemetry.Event {
	return event(EventStarted, r, now, telemetry.String("step_id", s.ID), telemetry.Bool("mandatory", s.Mode == ModeForced))
}

// completedEvent: step s of row r (before it advanced) completed.
func completedEvent(r tutorialdb.Row, s Step, now time.Time) telemetry.Event {
	return event(EventCompleted, r, now, telemetry.String("step_id", s.ID),
		telemetry.Int("duration_ms", now.Sub(r.StepStartedAt).Milliseconds()), telemetry.Bool("help_used", false))
}

// skippedEvent: row r was skipped at step s (no knowledge check in P2).
func skippedEvent(r tutorialdb.Row, s Step, reason string, now time.Time) telemetry.Event {
	return event(EventSkipped, r, now, telemetry.String("step_id", s.ID), telemetry.String("skip_reason", reason),
		telemetry.Bool("knowledge_check", false))
}
