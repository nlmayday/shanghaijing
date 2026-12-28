package tutorial

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
)

// Event triggers (ISS-223, 总指挥 2026-12-28). An optional flow whose
// first step carries one does not start when its node unlocks: it starts
// the first time the world reports a fact of that kind (Record), once its
// node is reached and the forced flow is done. Its progress row is the
// record that it fired: rows are never deleted, so it never fires again
// (a skipped flow never fires either).

// eventTriggers are the step triggers the world reports as facts.
var eventTriggers = []string{TriggerHeavyWindup}

// Trigger is what starts the flow: its first step's trigger.
func (f Flow) Trigger() string {
	if len(f.Steps) == 0 {
		return ""
	}
	return f.Steps[0].Trigger
}

// onEvent reports whether the flow starts on a world fact, not on its node.
func (f Flow) onEvent() bool { return slices.Contains(eventTriggers, f.Trigger()) }

// checkTriggers refuses an event trigger anywhere but on the first step of
// an optional flow.
func (f Flow) checkTriggers() error {
	for _, s := range f.Steps {
		if !slices.Contains(eventTriggers, s.Trigger) {
			continue
		}
		if s.Order != 1 || f.Mode != ModeOptional {
			return fmt.Errorf("tutorial: flow %s step %s: trigger %s only starts an optional flow's first step", f.ID, s.ID, s.Trigger)
		}
	}
	return nil
}

// triggers are the event triggers of the flows that never ran (the world
// reports facts of these kinds only). Node and forced flow are judged when
// the fact comes, so a node reached mid-session needs no new state.
func (sn *snapshot) triggers(rules Rules) []string {
	var out []string
	for _, f := range rules.Flows() {
		if _, ran := sn.rows[f.ID]; ran || f.Mode != ModeOptional || !f.onEvent() || slices.Contains(out, f.Trigger()) {
			continue
		}
		out = append(out, f.Trigger())
	}
	return out
}

// triggerable reports whether an event may start a flow now: the forced
// flow is done and no replay runs. Another optional flow may be active:
// the event flow is shown before it while it runs (flows in configuration
// order), and it resumes after.
func (sn *snapshot) triggerable(rules Rules) bool {
	forced, ok := sn.rows[rules.Forced().ID]
	if !ok || forced.State == tutorialdb.StateActive {
		return false
	}
	for _, r := range sn.rows {
		if r.State == tutorialdb.StateActive && r.Replay {
			return false
		}
	}
	return true
}

// startTriggered starts the first optional flow that never ran, whose node
// is reached and whose trigger is kind. A row a concurrent report already
// inserted is no change.
func (sn *snapshot) startTriggered(ctx context.Context, q pgx.Tx, rules Rules, character, account int64, kind string,
	now time.Time) (bool, error) {
	if !slices.Contains(eventTriggers, kind) || !sn.triggerable(rules) {
		return false, nil
	}
	for _, f := range rules.Flows() {
		if _, ran := sn.rows[f.ID]; ran || f.Mode != ModeOptional || f.Trigger() != kind || f.UnlockNode > sn.node {
			continue
		}
		r := start(f, character, account, now)
		inserted, err := tutorialdb.Insert(ctx, q, r, now)
		if err != nil || !inserted {
			return false, err
		}
		r.Version = 1
		sn.rows[r.Tutorial] = r
		sn.events = append(sn.events, startedEvent(r, f.Steps[0], now))
		return true, nil
	}
	return false, nil
}
