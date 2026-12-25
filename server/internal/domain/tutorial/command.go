package tutorial

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
)

// Item skip and replay (TutorialSkipItem, TutorialReplay; 14 §7.3,
// DEC-2026-157⑥⑦). They move progress only and grant nothing. The
// envelope request ID is the idempotency key: a request already applied
// to the flow (last_request_id and last_kind) answers accepted again
// without changing anything. A refusal changes nothing, so a retry is
// judged afresh.

// Stored kinds of the last command (tutorial_progress.last_kind).
const (
	kindSkipItem = "SKIP_ITEM"
	kindReplay   = "REPLAY"
)

// Command applies an item skip or a replay and returns its receipt and the
// active tutorial after it.
func (s *Service) Command(ctx context.Context, character, account int64, requestID string, kind pb.TutorialCommandKind,
	flowID string) (*pb.TutorialCommandReceipt, State, error) {
	rules := s.d.Rules()
	receipt := &pb.TutorialCommandReceipt{FlowId: flowID, Kind: kind}
	var st State
	_, err := s.in(ctx, character, func(q pgx.Tx, sn *snapshot) error {
		code, err := sn.command(ctx, q, rules, character, account, requestID, kind, flowID, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			receipt.ErrorCode = code
			return nil
		}
		receipt.Accepted = true
		st, err = s.state(ctx, q, rules, sn, account)
		return err
	})
	if err != nil {
		return nil, State{}, err
	}
	return receipt, st, nil
}

func (sn *snapshot) command(ctx context.Context, q pgx.Tx, rules Rules, character, account int64, requestID string,
	kind pb.TutorialCommandKind, flowID string, now time.Time) (pb.ErrorCode, error) {
	f, ok := rules.Flow(flowID)
	if !ok || requestID == "" {
		return pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, nil
	}
	row, found := sn.rows[f.ID]
	stored := map[pb.TutorialCommandKind]string{pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_SKIP_ITEM: kindSkipItem,
		pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_REPLAY: kindReplay}[kind]
	if stored == "" {
		return pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, nil
	}
	if found && row.LastRequestID == requestID && row.LastKind == stored {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	var next tutorialdb.Row
	var code pb.ErrorCode
	if kind == pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_REPLAY {
		next, code = sn.replayed(rules, f, row, found, now)
	} else {
		next, code = sn.skipped(f, row, found, character, account, now)
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return code, nil
	}
	next.LastRequestID, next.LastKind = requestID, stored
	if err := sn.store(ctx, q, next, found, now); err != nil {
		return 0, err
	}
	if next.State != tutorialdb.StateActive {
		sn.finished = f.ID
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, sn.startDue(ctx, q, rules, character, account, now)
}

// skipped is the row after an item skip: an unlocked optional flow that
// is active or never ran is SKIPPED; a replay of any flow returns to its
// outcome. The forced flow outside a replay is QUEST_TUTORIAL_SKIP_NOT_ALLOWED.
func (sn *snapshot) skipped(f Flow, row tutorialdb.Row, found bool, character, account int64,
	now time.Time) (tutorialdb.Row, pb.ErrorCode) {
	replaying := found && row.State == tutorialdb.StateActive && row.Replay
	if f.Mode == ModeForced && !replaying {
		return row, pb.ErrorCode_ERROR_CODE_QUEST_TUTORIAL_SKIP_NOT_ALLOWED
	}
	if !replaying && (!f.ItemSkip || f.UnlockNode > sn.node || (found && row.State != tutorialdb.StateActive)) {
		return row, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	}
	if !found {
		row = start(f, character, account, now)
	}
	reason := reasonItemSkip
	if replaying {
		reason = reasonReplayExit
	}
	cur, _ := f.step(row)
	sn.events = append(sn.events, skippedEvent(row, cur, reason, now))
	return skip(row, now), pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// replayed is the row after a replay: a finished replayable flow restarts
// at its first step while no other tutorial is active.
func (sn *snapshot) replayed(rules Rules, f Flow, row tutorialdb.Row, found bool, now time.Time) (tutorialdb.Row, pb.ErrorCode) {
	if !found || !f.Replayable || row.State == tutorialdb.StateActive || sn.active(rules) != "" {
		return row, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	}
	next := replay(row, now)
	sn.events = append(sn.events, startedEvent(next, f.Steps[0], now))
	return next, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// store writes r (an update of the row read, or a new row) and keeps the
// snapshot in step.
func (sn *snapshot) store(ctx context.Context, q pgx.Tx, r tutorialdb.Row, found bool, now time.Time) error {
	if found {
		if err := tutorialdb.Update(ctx, q, r, now); err != nil {
			return err
		}
		r.Version++
	} else {
		inserted, err := tutorialdb.Insert(ctx, q, r, now)
		if err != nil {
			return err
		}
		if !inserted {
			return tutorialdb.ErrStale
		}
		r.Version = 1
	}
	sn.rows[r.Tutorial] = r
	return nil
}

// Help lists every flow with its state and what the character may do now
// (TutorialHelpList).
func (s *Service) Help(ctx context.Context, character, _ int64) (*pb.TutorialHelpList, error) {
	rules := s.d.Rules()
	list := &pb.TutorialHelpList{}
	_, err := s.in(ctx, character, func(_ pgx.Tx, sn *snapshot) error {
		busy := sn.active(rules) != ""
		for _, f := range rules.Flows() {
			list.Entries = append(list.Entries, sn.entry(f, busy))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

var flowStates = map[string]pb.TutorialFlowState{tutorialdb.StateActive: pb.TutorialFlowState_TUTORIAL_FLOW_STATE_IN_PROGRESS,
	tutorialdb.StateCompleted: pb.TutorialFlowState_TUTORIAL_FLOW_STATE_COMPLETED,
	tutorialdb.StateSkipped:   pb.TutorialFlowState_TUTORIAL_FLOW_STATE_SKIPPED}

func (sn *snapshot) entry(f Flow, busy bool) *pb.TutorialHelpEntry {
	e := &pb.TutorialHelpEntry{FlowId: f.ID, TitleKey: f.TitleKey, Mode: modes[f.Mode]}
	row, found := sn.rows[f.ID]
	unlocked := f.UnlockNode <= sn.node
	switch {
	case found:
		e.State = flowStates[row.State]
	case unlocked:
		e.State = pb.TutorialFlowState_TUTORIAL_FLOW_STATE_AVAILABLE
	default:
		e.State = pb.TutorialFlowState_TUTORIAL_FLOW_STATE_LOCKED
	}
	active := found && row.State == tutorialdb.StateActive
	e.CanSkip = (active && row.Replay) || (f.Mode == ModeOptional && f.ItemSkip && unlocked && (!found || active))
	e.CanReplay = found && !active && f.Replayable && !busy
	if found && !row.FinishedAt.IsZero() {
		e.FinishedAtUnixMs = row.FinishedAt.UnixMilli()
	}
	return e
}
