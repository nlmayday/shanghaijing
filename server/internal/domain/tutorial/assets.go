package tutorial

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"
)

// The tutorial's two asset commands, one transaction each under the
// character lock: TUTORIAL_SKIP (the client's one-click skip, 14 §7.2) and
// TUTORIAL_GRANT (the server's early delivery at the configured step).
// Both grant through Grants, which makes the TUTORIAL entitlement of the
// flow once; a character's tutorial delivers at most one bundle
// (tutorial_progress.grant_request_id), so a skip after the delivery or a
// replay grants nothing.

// Grants grants a bundle for a tutorial inside the command's transaction
// (domain/reward.Granter).
type Grants interface {
	GrantTutorial(ctx context.Context, w *tx.Work, flowID, bundleID string) (tx.Outcome, bool, error)
}

// AssetDeps are the handlers' collaborators.
type AssetDeps struct {
	Rules  func() Rules
	Grants Grants
}

// GrantRequestID is the fixed request ID of a character's delivery for a
// flow (its retries and a reconnect's re-submission are one command).
func GrantRequestID(character int64, flowID string) string {
	return "tutorial-grant:" + strconv.FormatInt(character, 10) + ":" + flowID
}

var skipCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_QUEST_TUTORIAL_SKIP_NOT_ALLOWED,
	pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT}

// Register adds TUTORIAL_SKIP and TUTORIAL_GRANT to reg.
func Register(reg *tx.Registry, d AssetDeps) error {
	if d.Rules == nil || d.Grants == nil {
		return errors.New("tutorial: Register needs rules and grants")
	}
	h := assets{d: d}
	lock := func(c tx.Command) ([]tx.LockKey, error) {
		return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
	}
	events := []string{EventSkipped, instance.EventCreated, instance.EventMergedIn}
	for _, x := range []tx.Handler{
		{Operation: pb.AssetOperation_ASSET_OPERATION_TUTORIAL_SKIP, Run: h.skipAll, Codes: skipCodes, Events: events},
		{Operation: pb.AssetOperation_ASSET_OPERATION_TUTORIAL_GRANT, Run: h.grant, ServerOnly: true,
			Codes: []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT}, Events: events},
	} {
		x.Scope, x.Locks = tx.ScopeCharacter, lock
		if err := reg.Register(x); err != nil {
			return err
		}
	}
	return nil
}

type assets struct{ d AssetDeps }

// skipAll is TUTORIAL_SKIP: allowed while the character's forced flow is
// not finished (and not a replay) and another character of the account
// completed it; grants the flow's skip bundle unless the tutorial already
// delivered one, and finishes the flow as SKIPPED.
func (h assets) skipAll(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	f, ok := h.d.Rules().Flow(w.Cmd.Body.GetTutorialSkip().GetFlowId())
	if !ok || f.Mode != ModeForced || !f.SkipAll {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	row, found, err := tutorialdb.Get(ctx, w.Tx, w.Cmd.Actor, f.ID, true)
	if err != nil {
		return tx.Outcome{}, err
	}
	if found && (row.State != tutorialdb.StateActive || row.Replay) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_TUTORIAL_SKIP_NOT_ALLOWED), nil
	}
	done, err := tutorialdb.AccountCompleted(ctx, w.Tx, w.Cmd.Account, w.Cmd.Actor, f.ID)
	if err != nil || !done {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_TUTORIAL_SKIP_NOT_ALLOWED), err
	}
	if !found {
		row = start(f, w.Cmd.Actor, w.Cmd.Account, w.Now)
	}
	out := tx.Success(nil)
	if row.GrantRequestID == "" {
		if out, _, err = h.d.Grants.GrantTutorial(ctx, w, f.ID, f.SkipBundle); err != nil || out.Status != tx.StatusSuccess {
			return out, err
		}
		row.GrantRequestID = w.Cmd.RequestID
	}
	s, _ := f.step(row)
	next := skip(row, w.Now)
	if err := write(ctx, w.Tx, next, found, w); err != nil {
		return tx.Outcome{}, err
	}
	w.Emit(skippedEvent(row, s, reasonSkipAll, w.Now))
	return out, nil
}

// grant is TUTORIAL_GRANT: once the character's flow has reached the step
// that names a bundle, grant it once. An earlier step is refused; a
// delivery already made or a replay grants nothing.
func (h assets) grant(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, ok := w.Cmd.Payload.(*pb.TutorialGrant)
	f, known := h.d.Rules().Flow(p.GetFlowId())
	if !ok || !known {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	s, ok := stepByID(f, p.GetStepId())
	if !ok || s.GrantBundle == "" {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	row, found, err := tutorialdb.Get(ctx, w.Tx, w.Cmd.Actor, f.ID, true)
	if err != nil {
		return tx.Outcome{}, err
	}
	reached := found && (row.State != tutorialdb.StateActive || row.Step >= s.Order)
	if !reached {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	if row.GrantRequestID != "" || row.Replay {
		return tx.Success(nil), nil
	}
	out, _, err := h.d.Grants.GrantTutorial(ctx, w, f.ID, s.GrantBundle)
	if err != nil || out.Status != tx.StatusSuccess {
		return out, err
	}
	row.GrantRequestID = w.Cmd.RequestID
	if err := tutorialdb.Update(ctx, w.Tx, row, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	return out, nil
}

func stepByID(f Flow, id string) (Step, bool) {
	for _, s := range f.Steps {
		if s.ID == id {
			return s, true
		}
	}
	return Step{}, false
}

// write stores r: an update of the row read, or a new row.
func write(ctx context.Context, q tutorialdb.Querier, r tutorialdb.Row, found bool, w *tx.Work) error {
	if found {
		return tutorialdb.Update(ctx, q, r, w.Now)
	}
	inserted, err := tutorialdb.Insert(ctx, q, r, w.Now)
	if err == nil && !inserted {
		err = fmt.Errorf("%w: %d %s inserted concurrently", tutorialdb.ErrStale, r.Character, r.Tutorial)
	}
	return err
}
