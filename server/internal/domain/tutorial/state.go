package tutorial

import (
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
)

// Transitions of one progress row. They only compute the next row; the
// Service and the asset handlers write it.

// start is a new ACTIVE row at the first step.
func start(f Flow, character, account int64, now time.Time) tutorialdb.Row {
	return tutorialdb.Row{Character: character, Tutorial: f.ID, Account: account, State: tutorialdb.StateActive, Step: 1,
		Attempt: 1, StepStartedAt: now, StartedAt: now}
}

// step is the row's current step (false when the row is past the flow).
func (f Flow) step(r tutorialdb.Row) (Step, bool) {
	if r.Step < 1 || r.Step > len(f.Steps) {
		return Step{}, false
	}
	return f.Steps[r.Step-1], true
}

// advance completes the current step: the next one starts, or the flow
// finishes (a replay returns to COMPLETED, keeping the first completion).
func advance(r tutorialdb.Row, f Flow, now time.Time) tutorialdb.Row {
	if r.Step < len(f.Steps) {
		r.Step++
		r.StepStartedAt = now
		return r
	}
	r.State, r.FinishedAt, r.Replay = tutorialdb.StateCompleted, now, false
	if r.CompletedAt.IsZero() {
		r.CompletedAt = now
	}
	return r
}

// skip finishes an ACTIVE row without completing it: a replay returns to
// the outcome it replayed, anything else is SKIPPED.
func skip(r tutorialdb.Row, now time.Time) tutorialdb.Row {
	r.FinishedAt = now
	switch {
	case r.Replay && !r.CompletedAt.IsZero():
		r.State = tutorialdb.StateCompleted
	default:
		r.State = tutorialdb.StateSkipped
		if r.SkippedAt.IsZero() {
			r.SkippedAt = now
		}
	}
	r.Replay = false
	return r
}

// replay restarts a finished row from its first step as a replay.
func replay(r tutorialdb.Row, now time.Time) tutorialdb.Row {
	r.State, r.Step, r.Attempt, r.Replay = tutorialdb.StateActive, 1, r.Attempt+1, true
	r.StepStartedAt, r.FinishedAt = now, time.Time{}
	return r
}

// State is the active tutorial as the world shows and judges it.
type State struct {
	// Version rises with every committed change of the character's
	// progress (a map loop applies only a newer state).
	Version int64
	// Update is SelfState.tutorial and the TutorialStepUpdate to send: the
	// active step, or a flow with no step when it just ended; nil when no
	// tutorial is active and none just ended.
	Update *pb.TutorialStepUpdate
	// Watch is what the world judges for the active step (zero for none).
	Watch Watch
	// Grant is the result of a tutorial delivery this call made (nil for
	// none): the world shows its views to the player.
	Grant *pb.AssetCommandResult
	// Drop is the character's tutorial weapon lying on the ground (the
	// delivery dropped it at the player's feet, ISS-331), nil for none: the
	// world puts it on the loop of its map instance (idempotent).
	Drop *lootplan.GroundDropRecord
}

// Watch is the active step's completion condition with its targets.
type Watch struct {
	Flow, Step, Completion string
	Targets                []string
	MapID                  string
	Markers                []string
	RadiusMM               int64
	NPC, Action            string
	// Triggers are the event triggers (TriggerHeavyWindup) whose flow never
	// ran: the world reports a fact of such a kind, and only then. Set with
	// or without an active step.
	Triggers []string
}

// MarkerAt resolves a map marker to world millimetres; ok is false when
// the map or the marker is unknown.
type MarkerAt func(mapID, markerID string) (x, y int32, ok bool)

var modes = map[string]pb.TutorialMode{ModeForced: pb.TutorialMode_TUTORIAL_MODE_FORCED,
	ModeOptional: pb.TutorialMode_TUTORIAL_MODE_OPTIONAL}

// view is the step update and watch of row r of flow f; the skip offer is
// added by the caller.
func (rs Rules) view(f Flow, r tutorialdb.Row, at MarkerAt) State {
	s, ok := f.step(r)
	if r.State != tutorialdb.StateActive || !ok {
		return State{Update: &pb.TutorialStepUpdate{FlowId: f.ID}}
	}
	step := &pb.TutorialStep{FlowId: f.ID, StepId: s.ID, Mode: modes[s.Mode], Index: uint32(s.Order),
		Total: uint32(len(f.Steps)), TitleKey: s.TitleKey, HintKey: s.HintKey, HudElements: s.HUD}
	for _, h := range s.Highlights {
		step.Highlights = append(step.Highlights, rs.highlights(h, f, s, at)...)
	}
	w := Watch{Flow: f.ID, Step: s.ID, Completion: s.Completion, Targets: s.Targets, MapID: s.MapID, Markers: s.Markers,
		NPC: s.NPC, Action: s.Action}
	if s.Completion == EnterRadius {
		w.RadiusMM = rs.radiusMM
	}
	return State{Update: &pb.TutorialStepUpdate{FlowId: f.ID, Step: step}, Watch: w}
}

// highlights expands one configured highlight kind of step s of flow f:
// the move card, the step's world markers, or the HUD elements this step
// shows that the step before did not.
func (rs Rules) highlights(kind string, f Flow, s Step, at MarkerAt) []*pb.TutorialHighlight {
	switch kind {
	case "MOVE":
		return []*pb.TutorialHighlight{{Target: &pb.TutorialHighlight_Move{Move: &pb.TutorialMoveHint{}}}}
	case "WORLD":
		var out []*pb.TutorialHighlight
		for _, m := range s.Markers {
			wm := &pb.TutorialWorldMarker{MarkerId: m, RadiusMm: uint32(rs.radiusMM)}
			if at != nil {
				if x, y, ok := at(s.MapID, m); ok {
					wm.Position = &pb.Vec2{XMm: x, YMm: y}
				}
			}
			out = append(out, &pb.TutorialHighlight{Target: &pb.TutorialHighlight_World{World: wm}})
		}
		return out
	case "HUD":
		var out []*pb.TutorialHighlight
		var before []string
		if s.Order > 1 {
			before = f.Steps[s.Order-2].HUD
		}
		for _, e := range s.HUD {
			if slices.Contains(before, e) {
				continue
			}
			out = append(out, &pb.TutorialHighlight{Target: &pb.TutorialHighlight_Hud{Hud: &pb.TutorialHudHighlight{Element: e}}})
		}
		return out
	}
	return nil
}
