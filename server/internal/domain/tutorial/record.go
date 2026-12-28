package tutorial

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
)

// Record completes the active step when f matches it (the world reports
// committed facts outside its loop): the next step starts, or the flow
// finishes and a due optional flow starts. A fact that is an event
// trigger starts the flow waiting for it instead (trigger.go). changed is false when f did
// not match. A step that names a bundle submits its delivery after the
// commit.
func (s *Service) Record(ctx context.Context, character, account int64, f Fact) (State, bool, error) {
	rules := s.d.Rules()
	var st State
	changed := false
	sn, err := s.in(ctx, character, func(q pgx.Tx, sn *snapshot) error {
		var err error
		if changed, err = sn.record(ctx, q, rules, character, account, f, s.d.Clock.Now()); err != nil || !changed {
			return err
		}
		st, err = s.state(ctx, q, rules, sn, account)
		return err
	})
	if err != nil || !changed {
		return State{}, false, err
	}
	st.Grant = s.ensureGrant(ctx, rules, sn, account, f.At)
	st.Drop = s.liveDrop(ctx, character)
	return st, true, nil
}

// record applies f: it completes the active step (and a due optional
// flow starts after a finished one), or, as an event trigger, starts the
// flow waiting for it (ISS-223).
func (sn *snapshot) record(ctx context.Context, q pgx.Tx, rules Rules, character, account int64, f Fact,
	now time.Time) (bool, error) {
	changed, err := sn.advance(ctx, q, rules, character, f, now)
	if err != nil {
		return false, err
	}
	if !changed {
		return sn.startTriggered(ctx, q, rules, character, account, f.Kind, now)
	}
	return true, sn.startDue(ctx, q, rules, character, account, now)
}

// advance moves the active flow past its current step when f matches it.
func (sn *snapshot) advance(ctx context.Context, q pgx.Tx, rules Rules, character int64, f Fact, now time.Time) (bool, error) {
	id := sn.active(rules)
	if id == "" {
		return false, nil
	}
	flow, _ := rules.Flow(id)
	r, found, err := tutorialdb.Get(ctx, q, character, id, true)
	if err != nil || !found || r.State != tutorialdb.StateActive {
		return false, err
	}
	cur, ok := flow.step(r)
	if !ok || !cur.Matches(f) {
		return false, nil
	}
	next := advance(r, flow, now)
	if err := tutorialdb.Update(ctx, q, next, now); err != nil {
		return false, err
	}
	next.Version++
	sn.rows[id] = next
	sn.events = append(sn.events, completedEvent(r, cur, now))
	if ns, more := flow.step(next); more && next.State == tutorialdb.StateActive {
		sn.events = append(sn.events, startedEvent(next, ns, now))
	} else {
		sn.finished = id
	}
	return true, nil
}
