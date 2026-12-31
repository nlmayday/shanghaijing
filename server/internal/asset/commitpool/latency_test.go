package commitpool

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func bucketIndex(t *testing.T, bound time.Duration) int {
	t.Helper()
	for i, b := range LatencyBuckets {
		if b == bound {
			return i
		}
	}
	t.Fatalf("no bucket bound %v", bound)
	return -1
}

// A duration lands in the first bucket whose upper bound it does not
// exceed; one longer than every bound lands in the open last bucket.
func TestHistogramBucketPlacement(t *testing.T) {
	var h histogram
	h.record(0)
	h.record(time.Millisecond)                // exactly a bound: that bucket
	h.record(time.Millisecond + 1)            // just above: the next one
	h.record(150 * time.Millisecond)          // a mid bound
	h.record(2 * time.Second)                 // the last closed bound
	h.record(2*time.Second + time.Nanosecond) // open bucket
	h.record(9 * time.Second)                 // open bucket
	s := h.snapshot()
	want := map[int]uint64{0: 1, bucketIndex(t, time.Millisecond): 1, bucketIndex(t, 2*time.Millisecond): 1,
		bucketIndex(t, 150*time.Millisecond): 1, bucketIndex(t, 2*time.Second): 1, LatencyBucketCount - 1: 2}
	for i, n := range s.Hist {
		if n != want[i] {
			t.Errorf("bucket %d holds %d, want %d (hist %v)", i, n, want[i], s.Hist)
		}
	}
	if s.Count != 7 || s.Max != 9*time.Second {
		t.Errorf("count %d max %v", s.Count, s.Max)
	}
	wantSum := time.Millisecond + time.Millisecond + 1 + 150*time.Millisecond + 2*time.Second + 2*time.Second +
		time.Nanosecond + 9*time.Second
	if s.Sum != wantSum {
		t.Errorf("sum %v want %v", s.Sum, wantSum)
	}
}

// Percentiles are nearest-rank over the buckets: the bucket's upper bound,
// the maximum for the open bucket, 0 for an empty histogram.
func TestHistogramPercentiles(t *testing.T) {
	var empty histogram
	if s := empty.snapshot(); s.Count != 0 || s.P50 != 0 || s.P95 != 0 || s.P99 != 0 || s.Max != 0 {
		t.Fatalf("empty %+v", s)
	}
	var h histogram
	for range 50 {
		h.record(80 * time.Millisecond) // ≤ 100 ms
	}
	for range 45 {
		h.record(140 * time.Millisecond) // ≤ 150 ms
	}
	for range 4 {
		h.record(250 * time.Millisecond) // ≤ 300 ms
	}
	h.record(3 * time.Second) // open bucket
	s := h.snapshot()
	if s.P50 != 100*time.Millisecond || s.P95 != 150*time.Millisecond || s.P99 != 300*time.Millisecond {
		t.Errorf("p50 %v p95 %v p99 %v", s.P50, s.P95, s.P99)
	}
	var open histogram
	open.record(5 * time.Second)
	open.record(7 * time.Second)
	if s := open.snapshot(); s.P50 != 7*time.Second || s.P99 != 7*time.Second {
		t.Errorf("open-bucket percentiles %+v", s)
	}
}

// Recording allocates nothing (it runs once per stage per command).
func TestHistogramRecordDoesNotAllocate(t *testing.T) {
	var h histogram
	if n := testing.AllocsPerRun(1000, func() { h.record(42 * time.Millisecond) }); n != 0 {
		t.Fatalf("record allocates %v", n)
	}
	var l latency
	l.init()
	st := tx.Stages{Begin: time.Millisecond, Lock: time.Millisecond, HasBegin: true, HasLock: true}
	took := 9 * time.Millisecond
	if n := testing.AllocsPerRun(1000, func() {
		l.each(opMove, func(s *stageHists) {
			s.exec.record(took)
			s.transaction(st)
		})
	}); n != 0 {
		t.Fatalf("recording a command allocates %v", n)
	}
}

// busyRig is a one-worker pool whose executor takes 30 ms of fake time per
// command.
func busyRig(t *testing.T, exec func(tx.Command) tx.Reply) (*Pool, *fakeExec, *clock.Fake) {
	t.Helper()
	clk := clock.NewFake(epoch)
	fe := &fakeExec{}
	fe.exec = func(c tx.Command) tx.Reply {
		clk.Advance(30 * time.Millisecond)
		if exec != nil {
			return exec(c)
		}
		return tx.Reply{Result: &pb.AssetCommandResult{RequestId: c.RequestID, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}
	}
	p, err := New(Config{Workers: 1, QueueCap: 8, UnknownAttempts: 0, UnknownBackoff: time.Millisecond},
		Deps{Executor: fe, Accounts: fakeAccounts{}, Views: &fakeViews{}, Scopes: scopes{opMove: tx.ScopeCharacter},
			Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	return p, fe, clk
}

// Queue time runs from Submit to the worker taking the request: the second
// command waits while the only executor runs the first one.
func TestQueueTimeIsMeasuredWhileTheExecutorIsBusy(t *testing.T) {
	p, _, _ := busyRig(t, nil)
	for _, id := range []string{"q-1", "q-2", "q-3"} {
		if err := p.Submit(cmdReq(id, opMove, "1"), func(Reply) {}); err != nil {
			t.Fatal(err)
		}
	}
	p.drainOnce(context.Background())
	l := p.Latency().All
	q := l.Queue
	if q.Count != 3 || q.Hist[0] != 1 || q.Hist[bucketIndex(t, 50*time.Millisecond)] != 1 ||
		q.Hist[bucketIndex(t, 100*time.Millisecond)] != 1 || q.Max != 60*time.Millisecond ||
		q.Sum != 90*time.Millisecond {
		t.Errorf("queue %+v", q)
	}
	if l.Exec.Count != 3 || l.Exec.Sum != 90*time.Millisecond {
		t.Errorf("exec %+v", l.Exec)
	}
	// Total = queue + execution: 30, 60 and 90 ms.
	if l.Total.Count != 3 || l.Total.Sum != 180*time.Millisecond || l.Total.Max != 90*time.Millisecond {
		t.Errorf("total %+v", l.Total)
	}
	if op := p.Latency().ByOperation[opMove]; op.Queue.Count != 3 || op.Total.Count != 3 {
		t.Errorf("by operation %+v", op)
	}
}

// The executor's transaction stages are recorded only when reached;
// result queries and view loads record nothing.
func TestTransactionStagesFromTheExecutor(t *testing.T) {
	full := tx.Stages{Begin: time.Millisecond, Lock: 2 * time.Millisecond, DB: 7 * time.Millisecond,
		Commit: 3 * time.Millisecond, HasBegin: true, HasLock: true, HasDB: true, HasCommit: true}
	replies := map[string]tx.Stages{"s-full": full, "s-refused": {Begin: time.Millisecond, Lock: time.Millisecond,
		DB: 4 * time.Millisecond, HasBegin: true, HasLock: true, HasDB: true}, "s-replay": {}}
	p, _, _ := busyRig(t, func(c tx.Command) tx.Reply {
		return tx.Reply{Result: &pb.AssetCommandResult{RequestId: c.RequestID, Result: pb.AssetResult_ASSET_RESULT_SUCCESS},
			Stages: replies[c.RequestID]}
	})
	for _, id := range []string{"s-full", "s-refused", "s-replay"} {
		if err := p.Submit(cmdReq(id, opMove, "1"), func(Reply) {}); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Submit(Request{Character: char, RequestID: "s-full", Query: &pb.AssetResultQuery{RequestId: "s-full"}},
		func(Reply) {}); err != nil {
		t.Fatal(err)
	}
	if err := p.LoadView(Request{Character: char, View: &pb.AssetViewRequest{}}, func(Reply) {}); err != nil {
		t.Fatal(err)
	}
	p.drainOnce(context.Background())
	l := p.Latency().All
	if l.Begin.Count != 2 || l.Lock.Count != 2 || l.DB.Count != 2 || l.Commit.Count != 1 {
		t.Fatalf("stage counts begin %d lock %d db %d commit %d", l.Begin.Count, l.Lock.Count, l.DB.Count, l.Commit.Count)
	}
	if l.Lock.Sum != 3*time.Millisecond || l.DB.Sum != 11*time.Millisecond || l.Commit.Max != 3*time.Millisecond {
		t.Errorf("lock %v db %v commit %v", l.Lock.Sum, l.DB.Sum, l.Commit.Max)
	}
	if l.Queue.Count != 3 || l.Total.Count != 3 || l.Exec.Count != 3 {
		t.Errorf("queue %d total %d exec %d", l.Queue.Count, l.Total.Count, l.Exec.Count)
	}
	if op := p.Latency().ByOperation[opMove]; op.Commit.Count != 1 || op.Lock.Count != 2 {
		t.Errorf("by operation %+v", op)
	}
	if _, ok := p.Latency().ByOperation[opSettings]; ok {
		t.Error("an operation that never ran is listed")
	}
}
