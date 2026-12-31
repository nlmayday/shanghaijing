package loot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Pickup stage latency (总指挥 2026-12-31): the ground pickup path runs
// outside the commit pool, so Pickup records the pool's stages itself:
// queue from the loop handing the request out to Pickup starting, exec and
// the executor's transaction stages, total to the answer.

var tt0 = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

type timedExec struct {
	clk   *clock.Fake
	took  time.Duration
	reply tx.Reply
	calls int
}

func (e *timedExec) Execute(_ context.Context, c tx.Command) tx.Reply {
	e.calls++
	e.clk.Advance(e.took)
	r := e.reply
	if r.Result == nil {
		r.Result = &pb.AssetCommandResult{RequestId: c.RequestID, Operation: c.Operation,
			Result: pb.AssetResult_ASSET_RESULT_SUCCESS}
	}
	return r
}

type timedAccounts struct {
	clk  *clock.Fake
	took time.Duration
	err  error
}

func (a timedAccounts) AccountOf(context.Context, int64) (int64, error) {
	a.clk.Advance(a.took)
	return 1, a.err
}

type timingRig struct {
	svc  *Service
	clk  *clock.Fake
	exec *timedExec
	rec  *commitpool.StageRecorder
}

// newTimingRig: the account read takes 2 ms and the executor 30 ms of fake
// time; Decorate takes 1 ms.
func newTimingRig(accErr error) *timingRig {
	clk := clock.NewFake(tt0)
	r := &timingRig{clk: clk, exec: &timedExec{clk: clk, took: 30 * time.Millisecond}, rec: &commitpool.StageRecorder{}}
	r.svc = &Service{d: Deps{Exec: r.exec, Accounts: timedAccounts{clk: clk, took: 2 * time.Millisecond, err: accErr},
		Clock: clk, Timer: r.rec, Decorate: func(*pb.AssetViewSync) { clk.Advance(time.Millisecond) }}}
	return r
}

// handed is a request the loop handed out 5 ms before now.
func (r *timingRig) handed(drop int64) lootplan.PickupRequest {
	q := pickupReq(drop)
	q.HandedAt = r.clk.Now().Add(-5 * time.Millisecond)
	return q
}

var fullStages = tx.Stages{Begin: time.Millisecond, Lock: 2 * time.Millisecond, DB: 7 * time.Millisecond,
	Commit: 3 * time.Millisecond, HasBegin: true, HasLock: true, HasDB: true, HasCommit: true}

func TestPickupRecordsEveryStageOnSuccess(t *testing.T) {
	r := newTimingRig(nil)
	r.exec.reply = tx.Reply{Result: &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS,
		Views: &pb.AssetViewSync{}}, Stages: fullStages}
	if _, err := r.svc.Pickup(context.Background(), r.handed(7)); err != nil {
		t.Fatal(err)
	}
	s := r.rec.Snapshot()
	if s.Queue.Count != 1 || s.Queue.Sum != 5*time.Millisecond {
		t.Errorf("queue %+v", s.Queue)
	}
	if s.Exec.Count != 1 || s.Exec.Sum != 30*time.Millisecond {
		t.Errorf("exec %+v", s.Exec)
	}
	if s.Begin.Count != 1 || s.Lock.Sum != 2*time.Millisecond || s.DB.Sum != 7*time.Millisecond ||
		s.Commit.Sum != 3*time.Millisecond {
		t.Errorf("begin %+v lock %v db %v commit %v", s.Begin, s.Lock.Sum, s.DB.Sum, s.Commit.Sum)
	}
	// Total: 5 queued + 2 account + 30 executor + 1 decorate.
	if s.Total.Count != 1 || s.Total.Sum != 38*time.Millisecond {
		t.Errorf("total %+v", s.Total)
	}
}

// A refusal in the transaction (the drop was taken) stops before COMMIT:
// no commit stage; queue, exec and total as on success.
func TestPickupRecordsStagesOnRejection(t *testing.T) {
	r := newTimingRig(nil)
	r.exec.reply = tx.Reply{Result: &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED},
		Stages: tx.Stages{Begin: time.Millisecond, Lock: time.Millisecond, DB: 4 * time.Millisecond,
			HasBegin: true, HasLock: true, HasDB: true}}
	res, err := r.svc.Pickup(context.Background(), r.handed(7))
	if err != nil || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED {
		t.Fatalf("result %v %v", res, err)
	}
	s := r.rec.Snapshot()
	if s.Queue.Count != 1 || s.Exec.Count != 1 || s.Total.Count != 1 || s.Begin.Count != 1 || s.Lock.Count != 1 ||
		s.DB.Count != 1 || s.Commit.Count != 0 {
		t.Errorf("counts queue %d exec %d total %d begin %d lock %d db %d commit %d", s.Queue.Count, s.Exec.Count,
			s.Total.Count, s.Begin.Count, s.Lock.Count, s.DB.Count, s.Commit.Count)
	}
}

// A replay (or anything else the executor answers without the business
// transaction) records queue, exec and total only.
func TestPickupReplayRecordsNoTransactionStage(t *testing.T) {
	r := newTimingRig(nil)
	if _, err := r.svc.Pickup(context.Background(), r.handed(7)); err != nil {
		t.Fatal(err)
	}
	s := r.rec.Snapshot()
	if s.Queue.Count != 1 || s.Exec.Count != 1 || s.Total.Count != 1 || s.Begin.Count+s.Lock.Count+s.DB.Count+
		s.Commit.Count != 0 {
		t.Errorf("replay stages %+v", s)
	}
}

// Failures before the executor (account read failed, malformed request)
// record queue and total, like the pool's; nothing ran, so no exec.
func TestPickupFailureBeforeTheExecutorRecordsQueueAndTotal(t *testing.T) {
	r := newTimingRig(errors.New("db down"))
	if _, err := r.svc.Pickup(context.Background(), r.handed(7)); err == nil {
		t.Fatal("account failure not reported")
	}
	bad := r.handed(0)
	var ref *Refusal
	if _, err := r.svc.Pickup(context.Background(), bad); !errors.As(err, &ref) {
		t.Fatalf("malformed: %v", err)
	}
	s := r.rec.Snapshot()
	if s.Queue.Count != 2 || s.Total.Count != 2 || s.Exec.Count != 0 || s.Begin.Count != 0 || r.exec.calls != 0 {
		t.Errorf("queue %d total %d exec %d begin %d executor calls %d", s.Queue.Count, s.Total.Count, s.Exec.Count,
			s.Begin.Count, r.exec.calls)
	}
	// The account failure: 5 queued + 2 account read.
	if s.Total.Max != 7*time.Millisecond {
		t.Errorf("total max %v", s.Total.Max)
	}
}

// A request without a hand-out time (not from a map loop) has no queue or
// total; exec and the transaction stages are still recorded. No timer
// records nothing and changes nothing.
func TestPickupWithoutHandOutTimeOrTimer(t *testing.T) {
	r := newTimingRig(nil)
	r.exec.reply = tx.Reply{Stages: fullStages}
	if _, err := r.svc.Pickup(context.Background(), pickupReq(7)); err != nil {
		t.Fatal(err)
	}
	s := r.rec.Snapshot()
	if s.Queue.Count != 0 || s.Total.Count != 0 || s.Exec.Count != 1 || s.Commit.Count != 1 {
		t.Errorf("unstamped: queue %d total %d exec %d commit %d", s.Queue.Count, s.Total.Count, s.Exec.Count,
			s.Commit.Count)
	}
	r.svc.d.Timer = nil
	res, err := r.svc.Pickup(context.Background(), r.handed(7))
	if err != nil || res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || len(res.GetPickups()) != 1 {
		t.Fatalf("without timer: %v %v", res, err)
	}
}

// Recording one pickup's stages allocates nothing.
func TestPickupTimingDoesNotAllocate(t *testing.T) {
	r := newTimingRig(nil)
	handed, start := tt0.Add(-5*time.Millisecond), tt0
	if n := testing.AllocsPerRun(1000, func() {
		r.svc.timeExec(30*time.Millisecond, fullStages)
		r.svc.timePickup(handed, start)
	}); n != 0 {
		t.Fatalf("recording allocates %v", n)
	}
}
