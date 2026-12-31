package commitpool

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// A StageRecorder (总指挥 2026-12-31: the ground pickup path, which runs
// outside the pool) keeps the same stage histograms as the pool: queue,
// exec and total as given, the transaction stages only when reached.
func TestStageRecorderRecordsEachStage(t *testing.T) {
	var r StageRecorder
	r.Queue(4 * time.Millisecond)
	r.Exec(30 * time.Millisecond)
	r.Transaction(tx.Stages{Begin: time.Millisecond, Lock: 2 * time.Millisecond, DB: 7 * time.Millisecond,
		HasBegin: true, HasLock: true, HasDB: true})
	r.Total(40 * time.Millisecond)
	s := r.Snapshot()
	if s.Queue.Count != 1 || s.Queue.Sum != 4*time.Millisecond || s.Exec.Sum != 30*time.Millisecond ||
		s.Total.Max != 40*time.Millisecond {
		t.Errorf("queue %+v exec %+v total %+v", s.Queue, s.Exec, s.Total)
	}
	if s.Begin.Count != 1 || s.Lock.Sum != 2*time.Millisecond || s.DB.Sum != 7*time.Millisecond || s.Commit.Count != 0 {
		t.Errorf("begin %d lock %v db %v commit %d", s.Begin.Count, s.Lock.Sum, s.DB.Sum, s.Commit.Count)
	}
}

// A nil recorder records nothing and does not panic (a service built
// without one).
func TestNilStageRecorderIsANoOp(t *testing.T) {
	var r *StageRecorder
	r.Queue(time.Millisecond)
	r.Exec(time.Millisecond)
	r.Transaction(tx.Stages{HasBegin: true})
	r.Total(time.Millisecond)
	if s := r.Snapshot(); s.Total.Count != 0 {
		t.Errorf("nil recorder snapshot %+v", s.Total)
	}
}

// Recording on a StageRecorder allocates nothing.
func TestStageRecorderDoesNotAllocate(t *testing.T) {
	var r StageRecorder
	st := tx.Stages{Begin: time.Millisecond, Lock: time.Millisecond, DB: time.Millisecond, Commit: time.Millisecond,
		HasBegin: true, HasLock: true, HasDB: true, HasCommit: true}
	if n := testing.AllocsPerRun(1000, func() {
		r.Queue(time.Millisecond)
		r.Exec(9 * time.Millisecond)
		r.Transaction(st)
		r.Total(12 * time.Millisecond)
	}); n != 0 {
		t.Fatalf("recording allocates %v", n)
	}
}

// The pool's Latency lists each named path that recorded at least once in
// Paths, apart from the pool's own commands (All and ByOperation).
func TestPoolLatencyListsPathsThatRan(t *testing.T) {
	pick, idle := &StageRecorder{}, &StageRecorder{}
	p, err := New(Config{Workers: 1, QueueCap: 4, UnknownBackoff: time.Millisecond},
		Deps{Executor: &fakeExec{}, Accounts: fakeAccounts{}, Views: &fakeViews{}, Scopes: scopes{},
			Clock: clock.NewFake(epoch), Paths: map[string]*StageRecorder{"LOOT_PICKUP": pick, "IDLE": idle}})
	if err != nil {
		t.Fatal(err)
	}
	pick.Queue(time.Millisecond)
	pick.Total(3 * time.Millisecond)
	l := p.Latency()
	if got := l.Paths["LOOT_PICKUP"]; got.Total.Count != 1 || got.Queue.Count != 1 {
		t.Errorf("LOOT_PICKUP %+v", got)
	}
	if _, ok := l.Paths["IDLE"]; ok {
		t.Error("a path that never recorded is listed")
	}
	if l.All.Total.Count != 0 || len(l.ByOperation) != 0 {
		t.Errorf("a path's records leak into the pool's: all %+v ops %v", l.All.Total, l.ByOperation)
	}
}

// A path needs a recorder and a name that is not empty and not an asset
// operation's (both are listed under operations).
func TestPoolRejectsBadPaths(t *testing.T) {
	op := pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE.String()[len("ASSET_OPERATION_"):]
	for name, paths := range map[string]map[string]*StageRecorder{
		"nil recorder": {"LOOT_PICKUP": nil},
		"empty name":   {"": {}},
		"op name":      {op: {}},
	} {
		_, err := New(Config{Workers: 1, QueueCap: 4, UnknownBackoff: time.Millisecond},
			Deps{Executor: &fakeExec{}, Accounts: fakeAccounts{}, Views: &fakeViews{}, Scopes: scopes{},
				Clock: clock.NewFake(epoch), Paths: paths})
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
