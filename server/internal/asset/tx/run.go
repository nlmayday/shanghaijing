package tx

import (
	"context"
	"errors"
	"fmt"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// retry is FAILED_RETRYABLE: allowed only when nothing was committed (§2).
func retry(code pb.ErrorCode) Outcome { return Outcome{Status: StatusRetryable, Code: code} }

// Retry is a handler's FAILED_RETRYABLE (ISS-284: a refund whose use has
// not committed yet): the business transaction is rolled back, no result
// is stored, so the same request_id runs again later; refusal events are
// not emitted.
func Retry(code pb.ErrorCode) Outcome { return retry(code) }

// run executes the command in one transaction bounded by the commit
// timeout: begin, business locks in the global order, handler, result row,
// commit.
func (e *Executor) run(ctx context.Context, cmd Command, h Handler, cfg string) (rep Reply) {
	var st Stages
	defer func() { rep.Stages = st }()
	locks, err := h.Locks(cmd)
	if err == nil && !validLocks(locks) {
		err = fmt.Errorf("%w: lock keys %v", ErrInvalid, locks)
	}
	if err != nil {
		return e.final(ctx, cmd, FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), cfg, err)
	}
	w := &Work{Cmd: cmd, Now: e.d.Clock.Now(), RootEventID: "cmd:" + e.d.IDs.Next().String(), ConfigHash: cfg,
		IDs: e.d.IDs, lookup: e.d.Store.Lookup}
	tctx, cancel := context.WithTimeout(ctx, e.d.Config.CommitTimeout)
	defer cancel()
	began := e.d.Clock.Now()
	tx, err := e.d.Store.Begin(tctx)
	st.Begin, st.HasBegin = e.since(began), true
	if err != nil {
		return e.unstored(ctx, cmd, retry(pb.ErrorCode_ERROR_CODE_UNAVAILABLE), cfg, err)
	}
	out, err := e.body(tctx, tx, h, w, locks, &st)
	if err != nil || out.Status != StatusSuccess {
		e.rollback(ctx, tx)
		if err != nil {
			return e.failed(ctx, tctx, cmd, cfg, err)
		}
		if out.Status == StatusRetryable {
			return e.unstored(ctx, cmd, out, cfg, nil)
		}
		rep := e.final(ctx, cmd, out, cfg)
		if !rep.Replayed {
			e.announceRefusal(ctx, w)
		}
		return rep
	}
	return e.commit(ctx, tctx, tx, w, out, &st)
}

// body takes the locks and runs the handler, timing both into st.
func (e *Executor) body(ctx context.Context, tx Tx, h Handler, w *Work, locks []LockKey, st *Stages) (Outcome, error) {
	start := e.d.Clock.Now()
	st.HasLock = true
	for _, k := range SortLocks(locks) {
		if err := tx.Lock(ctx, k); err != nil {
			st.Lock = e.since(start)
			return Outcome{}, fmt.Errorf("tx: lock %d/%d: %w", k.Type, k.ID, err)
		}
	}
	st.Lock = e.since(start)
	w.Tx = tx
	start = e.d.Clock.Now()
	out, err := h.Run(ctx, w)
	st.DB, st.HasDB = e.since(start), true
	if err != nil {
		return Outcome{}, err
	}
	if out.Status != StatusSuccess && out.Status != StatusRejected && out.Status != StatusFinal &&
		out.Status != StatusRetryable {
		return Outcome{}, fmt.Errorf("%w: %s answered status %q", ErrInvariant, h.Operation, out.Status)
	}
	return out, nil
}

// failed answers a transaction that ended in an error before the commit:
// nothing was committed.
func (e *Executor) failed(ctx, tctx context.Context, cmd Command, cfg string, err error) Reply {
	switch {
	case errors.Is(err, ErrInvariant):
		return e.final(ctx, cmd, FailFinal(pb.ErrorCode_ERROR_CODE_ASSET_INVARIANT_FROZEN), cfg, err)
	case errors.Is(err, ErrLockTimeout) || errors.Is(err, context.DeadlineExceeded) || tctx.Err() != nil:
		return e.unstored(ctx, cmd, retry(pb.ErrorCode_ERROR_CODE_ASSET_LOCK_TIMEOUT), cfg, err)
	}
	return e.unstored(ctx, cmd, retry(pb.ErrorCode_ERROR_CODE_INTERNAL), cfg, err)
}

// commit writes the result row in the business transaction and commits;
// the result row counts into st.DB, the commit into st.Commit.
func (e *Executor) commit(ctx, tctx context.Context, tx Tx, w *Work, out Outcome, st *Stages) Reply {
	cmd := w.Cmd
	start := e.d.Clock.Now()
	res := e.result(cmd, out, w.RootEventID, w.Now)
	rec, err := e.record(cmd, res, w.ConfigHash, w.Now)
	if err == nil {
		err = tx.SaveResult(tctx, rec)
	}
	if err == nil && e.d.BeforeCommit != nil {
		err = e.d.BeforeCommit(tctx, cmd)
	}
	st.DB += e.since(start)
	if err != nil {
		e.rollback(ctx, tx)
		if errors.Is(err, ErrDuplicate) {
			return e.raced(ctx, cmd, w.ConfigHash, err)
		}
		return e.failed(ctx, tctx, cmd, w.ConfigHash, err)
	}
	start = e.d.Clock.Now()
	err = tx.Commit(tctx)
	st.Commit, st.HasCommit = e.since(start), true
	if err != nil {
		return e.unknown(ctx, w, err)
	}
	e.announce(ctx, w)
	e.logResult(ctx, cmd, res, w.ConfigHash, nil, false)
	return Reply{Result: res}
}

// unknown resolves a commit whose outcome was lost by reading the result
// table: the stored result when the commit happened, UNKNOWN otherwise
// (§1.1 failure 2; the pending mark stays).
func (e *Executor) unknown(ctx context.Context, w *Work, commitErr error) Reply {
	fresh, cancel := e.fresh(ctx)
	defer cancel()
	rec, found, err := e.d.Store.Lookup(fresh, w.Cmd.Key)
	if err == nil && found && rec.RequestHash == w.Cmd.RequestHash {
		e.announce(ctx, w)
		rep := e.fromRecord(ctx, w.Cmd, rec)
		rep.Replayed = false
		return rep
	}
	return e.unstored(ctx, w.Cmd, Outcome{Status: StatusUnknown, Code: pb.ErrorCode_ERROR_CODE_TIMEOUT}, w.ConfigHash,
		errors.Join(commitErr, err))
}

// raced answers a command whose result another process stored first.
func (e *Executor) raced(ctx context.Context, cmd Command, cfg string, cause error) Reply {
	fresh, cancel := e.fresh(ctx)
	defer cancel()
	rec, found, err := e.d.Store.Lookup(fresh, cmd.Key)
	if err != nil || !found {
		return e.unstored(ctx, cmd, retry(pb.ErrorCode_ERROR_CODE_INTERNAL), cfg, errors.Join(cause, err))
	}
	return e.fromRecord(ctx, cmd, rec)
}

// final stores a REJECTED or FAILED_FINAL result in a transaction of its
// own (the business transaction was rolled back) and answers it.
func (e *Executor) final(ctx context.Context, cmd Command, out Outcome, cfg string, causes ...error) Reply {
	now := e.d.Clock.Now()
	res := e.result(cmd, out, "", now)
	rec, err := e.record(cmd, res, cfg, now)
	if err == nil {
		fresh, cancel := e.fresh(ctx)
		err = e.d.Store.SaveFinal(fresh, rec)
		cancel()
	}
	if errors.Is(err, ErrDuplicate) {
		return e.raced(ctx, cmd, cfg, err)
	}
	if err != nil {
		causes = append(causes, fmt.Errorf("result not stored: %w", err))
	}
	e.logResult(ctx, cmd, res, cfg, errors.Join(causes...), false)
	return Reply{Result: res}
}

// unstored answers a result that is not kept: invalid commands, retryable
// failures, UNKNOWN and REQUEST_ID_REUSED.
func (e *Executor) unstored(ctx context.Context, cmd Command, out Outcome, cfg string, cause error) Reply {
	res := e.result(cmd, out, "", e.d.Clock.Now())
	e.logResult(ctx, cmd, res, cfg, cause, false)
	return Reply{Result: res}
}

func (e *Executor) rollback(ctx context.Context, tx Tx) {
	fresh, cancel := e.fresh(ctx)
	defer cancel()
	if err := tx.Rollback(fresh); err != nil {
		e.d.Log.WarnContext(ctx, "asset command: rollback", "error", err.Error())
	}
}

// fresh is a context for clean-up work that must outlive the command's
// deadline, still bounded by the commit timeout.
func (e *Executor) fresh(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), e.d.Config.CommitTimeout)
}

// since is the time elapsed from start on the executor's clock.
func (e *Executor) since(start time.Time) time.Duration { return e.d.Clock.Now().Sub(start) }
