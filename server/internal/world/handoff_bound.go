package world

import (
	"context"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Bounded handoff runs (ISS-395 补充). A handoff run (handoff for a region
// exit or teleport, recallCommit for a recall landing) runs under one
// deadline, asset_tx.handoff_run_timeout_ms from its start, so it always
// ends and records its end (handoff_wait.go). Its blocking calls:
//
//   - onLoop (awaitAssets' polls, leaving the source map, the join of
//     arrive, the view refresh, strand's leave): returns at the context's
//     end unless the loop already started the task (then one tick);
//   - the position transaction (settle): each send bounded by the commit
//     timeout, a bounded number of resends, the backoff ends with the
//     context;
//   - Store.Save, TestMarks.TestCharacter: under the context (the latter
//     also bounded by the commit timeout).
//
// What follows the deadline settles by the database: before the position
// committed the player is put back (EndHandoff); after it committed (or
// while its outcome is unknown) the position is rolled back first, then
// the player is put back (or, after leaving the source map, rejoins it
// with a MAP_CHANGE snapshot); a failed rollback or rejoin strands it
// (taken off every map, disconnected). These steps run past the run's
// deadline, each under its own bound (cleanupCtx; every rollback send under
// the commit timeout), so the run still ends.

// handoffRunParam bounds a handoff run.
const handoffRunParam = "param:ASSET-TX-V1/asset_tx.handoff_run_timeout_ms"

// bindHandoffRun reads the handoff run bound (after the commit timeout and
// the resend bounds): above the wait for asset commands in flight (the
// commit timeout), one position transaction's worst case and the join
// (one more commit timeout).
func (r *Runtime) bindHandoffRun(src bind.Source) error {
	v, err := bind.Resolver{Src: src}.Value(handoffRunParam)
	if err != nil {
		return err
	}
	ms, ok := intOf(v)
	floor := 2*int64(r.handoffWait) + int64(r.relocRetries+1)*int64(r.handoffWait) + int64(r.relocRetries)*int64(r.relocBackoff)
	if !ok || ms <= floor {
		return fmt.Errorf("%s: %v is not above the asset wait, a send's worst case and the join, %d ms", handoffRunParam, v, floor)
	}
	r.handoffRun = num.Millis(ms)
	return nil
}

// cleanupCtx bounds one step that settles a handoff after its run's
// deadline may have passed: the commit timeout, detached from the run's
// own end.
func (s *Service) cleanupCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return s.commitCtx(context.WithoutCancel(ctx))
}

// handoffDeadline is the default handoff run bound:
// asset_tx.handoff_run_timeout_ms from the run's start.
func (s *Service) handoffDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, time.Duration(s.deps.Runtime.handoffRun)*time.Millisecond)
}
