package tx

import (
	"context"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// timedFx advances the fake clock inside each store call: Begin 1 ms,
// every Lock 3 ms, SaveResult 4 ms, Commit 5 ms, and the handler 10 ms.
func timedFx(t *testing.T) *fx {
	t.Helper()
	f := newFx(t)
	f.locks = []LockKey{{ResItem, 9}, {ResItem, 7}}
	cost := map[string]time.Duration{"begin": time.Millisecond, "lock": 3 * time.Millisecond,
		"save": 4 * time.Millisecond, "commit": 5 * time.Millisecond}
	f.s.on = func(call string) { f.clk.Advance(cost[call]) }
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		f.clk.Advance(10 * time.Millisecond)
		w.Tx.(*memTx).stage("moved", 1)
		return Success(nil), nil
	}
	return f
}

// A committed command reports every stage: begin (Store.Begin), lock (the
// sorted business locks), db (handler and result row, after the locks and
// before COMMIT) and commit (Tx.Commit).
func TestStagesOfACommittedCommand(t *testing.T) {
	f := timedFx(t)
	rep := f.e.Execute(context.Background(), moveCmd(charA, "st-1"))
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("result %+v", rep.Result)
	}
	want := Stages{Begin: time.Millisecond, Lock: 6 * time.Millisecond, DB: 14 * time.Millisecond,
		Commit: 5 * time.Millisecond, HasBegin: true, HasLock: true, HasDB: true, HasCommit: true}
	if rep.Stages != want {
		t.Fatalf("stages %+v want %+v", rep.Stages, want)
	}
	// A replay reads the stored result and opens no business transaction.
	if again := f.e.Execute(context.Background(), moveCmd(charA, "st-1")); !again.Replayed || again.Stages != (Stages{}) {
		t.Fatalf("replay %+v stages %+v", again.Replayed, again.Stages)
	}
}

// Stages not reached are not reported: a handler's refusal rolls back
// before COMMIT; a lock failure never runs the handler; a failed Begin
// takes no locks.
func TestStagesStopWhereTheCommandStopped(t *testing.T) {
	f := timedFx(t)
	f.run = func(context.Context, *Work) (Outcome, error) {
		f.clk.Advance(10 * time.Millisecond)
		return Reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID), nil
	}
	rep := f.e.Execute(context.Background(), moveCmd(charA, "st-refused"))
	want := Stages{Begin: time.Millisecond, Lock: 6 * time.Millisecond, DB: 10 * time.Millisecond,
		HasBegin: true, HasLock: true, HasDB: true}
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED || rep.Stages != want {
		t.Fatalf("refused: %v stages %+v", rep.Result.GetResult(), rep.Stages)
	}

	f = timedFx(t)
	f.s.lockErr = ErrLockTimeout
	rep = f.e.Execute(context.Background(), moveCmd(charA, "st-lock"))
	want = Stages{Begin: time.Millisecond, Lock: 3 * time.Millisecond, HasBegin: true, HasLock: true}
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || rep.Stages != want {
		t.Fatalf("lock timeout: %v stages %+v", rep.Result.GetResult(), rep.Stages)
	}

	f = timedFx(t)
	f.s.failBegin = errInjected
	rep = f.e.Execute(context.Background(), moveCmd(charA, "st-begin"))
	want = Stages{Begin: time.Millisecond, HasBegin: true}
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || rep.Stages != want {
		t.Fatalf("begin failure: %v stages %+v", rep.Result.GetResult(), rep.Stages)
	}
}
