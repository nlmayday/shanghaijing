package requestdb_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Asset command stage latency (总指挥 2026-12-31) on the real executor and
// database, with the system clock: one committed command records each
// stage once with a measured round trip; a replay opens no transaction, so
// only queue, exec and total grow.
func TestPoolRecordsEachStageOncePerCommand(t *testing.T) {
	v := newEnv(t, 5*time.Second)
	e, err := tx.NewExecutor(tx.Deps{Store: v.store, Registry: v.reg, Clock: clock.System{}, IDs: v.ids,
		ConfigHash: func() string { return cfgHash }, Log: slog.New(slog.DiscardHandler),
		Config: tx.Config{CommitTimeout: v.timeout, ResultRetention: 24 * time.Hour}})
	must(t, err)
	p, err := commitpool.New(commitpool.Config{Workers: 2, QueueCap: 16, UnknownAttempts: 1, UnknownBackoff: time.Millisecond},
		commitpool.Deps{Executor: e, Accounts: itemdb.New(v.f.Pool), Views: assetview.New(v.f.Pool), Scopes: v.reg,
			Clock: clock.System{}})
	must(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go p.Run(ctx)

	if r := submit(t, p, poolMove("lat-1")); r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("command %+v", r.Result)
	}
	l := p.Latency().All
	for name, h := range map[string]commitpool.Histogram{"queue": l.Queue, "begin": l.Begin, "lock": l.Lock, "db": l.DB,
		"commit": l.Commit, "exec": l.Exec, "total": l.Total} {
		if h.Count != 1 {
			t.Errorf("%s recorded %d times", name, h.Count)
		}
	}
	// Each of these is at least one round trip to the dev machine.
	if l.Lock.Sum <= 0 || l.DB.Sum <= 0 || l.Commit.Sum <= 0 || l.Total.Sum < l.Lock.Sum+l.DB.Sum+l.Commit.Sum {
		t.Errorf("lock %v db %v commit %v total %v", l.Lock.Sum, l.DB.Sum, l.Commit.Sum, l.Total.Sum)
	}
	if op := p.Latency().ByOperation[opMove]; op.Commit.Count != 1 {
		t.Errorf("ITEM_MOVE %+v", op)
	}

	if r := submit(t, p, poolMove("lat-1")); r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("replay %+v", r.Result)
	}
	l = p.Latency().All
	if l.Queue.Count != 2 || l.Exec.Count != 2 || l.Total.Count != 2 ||
		l.Begin.Count != 1 || l.Lock.Count != 1 || l.DB.Count != 1 || l.Commit.Count != 1 {
		t.Errorf("after replay: queue %d exec %d total %d begin %d lock %d db %d commit %d", l.Queue.Count, l.Exec.Count,
			l.Total.Count, l.Begin.Count, l.Lock.Count, l.DB.Count, l.Commit.Count)
	}
}
