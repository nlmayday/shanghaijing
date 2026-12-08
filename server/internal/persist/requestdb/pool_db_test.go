package requestdb_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// The commit pool (P2-B04) on the real executor and result tables: what a
// map loop's restart sees after a command died before or after its commit.

func runPool(t *testing.T, e *tx.Executor, reg *tx.Registry, pool *pgxpool.Pool) *commitpool.Pool {
	t.Helper()
	p, err := commitpool.New(commitpool.Config{Workers: 2, QueueCap: 16, UnknownAttempts: 1, UnknownBackoff: time.Millisecond},
		commitpool.Deps{Executor: e, Accounts: itemdb.New(pool), Views: assetview.New(pool), Scopes: reg, Clock: clock.NewFake(t0)})
	must(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go p.Run(ctx)
	return p
}

func submit(t *testing.T, p *commitpool.Pool, req commitpool.Request) commitpool.Reply {
	t.Helper()
	ch := make(chan commitpool.Reply, 1)
	must(t, p.Submit(req, func(r commitpool.Reply) { ch <- r }))
	select {
	case r := <-ch:
		return r
	case <-time.After(persisttest.Timeout):
		t.Fatal("no reply")
		return commitpool.Reply{}
	}
}

func poolMove(req string) commitpool.Request {
	return commitpool.Request{Character: charA, RequestID: req, Tick: 7, Command: &pb.AssetCommand{RequestId: req, Operation: opMove,
		TargetIds: []string{"1001"}, Body: &pb.AssetCommand_ItemMove{ItemMove: &pb.ItemMove{}}}}
}

func poolQuery(req string) commitpool.Request {
	return commitpool.Request{Character: charA, RequestID: req, Query: &pb.AssetResultQuery{RequestId: req}}
}

// TX-016, ITEM-013: the transaction dies before its commit (the process is
// killed): nothing changed, no result stored; the restarted loop's query
// says the command never arrived, and resending it runs it once.
func TestPoolKilledBeforeCommitLeavesNoHalfAsset(t *testing.T) {
	v := newEnv(t, 5*time.Second)
	killed := v.executor(t, v.store, func(context.Context, tx.Command) error { return errors.New("process killed") })
	p := runPool(t, killed, v.reg, v.f.Pool)
	r := submit(t, p, poolMove("k-1"))
	if r.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS || v.version(t, itemX) != 0 || v.results(t, "k-1") != 0 {
		t.Fatalf("killed before commit: %+v, version %d", r.Result, v.version(t, itemX))
	}
	restarted := runPool(t, v.e, v.reg, v.f.Pool)
	if q := submit(t, restarted, poolQuery("k-1")).QueryReply; q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND {
		t.Fatalf("query after restart %+v", q)
	}
	if r := submit(t, restarted, poolMove("k-1")); r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || v.version(t, itemX) != 1 {
		t.Fatalf("resend %+v, version %d", r.Result, v.version(t, itemX))
	}
}

// TX-017, ITEM-013: the database committed but the loop never got the
// receipt (it was killed): the restarted loop finds the committed result by
// request_id, and resending does not run the command again.
func TestPoolCommittedWithoutReceiptIsFoundNotRunAgain(t *testing.T) {
	v := newEnv(t, 5*time.Second)
	p := runPool(t, v.e, v.reg, v.f.Pool)
	must(t, p.Submit(poolMove("c-1"), func(commitpool.Reply) {})) // the loop dies; nobody reads the reply
	deadline := time.Now().Add(persisttest.Timeout)
	for v.results(t, "c-1") == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	restarted := runPool(t, v.e, v.reg, v.f.Pool)
	q := submit(t, restarted, poolQuery("c-1")).QueryReply
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND || q.GetResult().GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("query after restart %+v", q)
	}
	r := submit(t, restarted, poolMove("c-1"))
	if r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || v.runs.Load() != 1 || v.version(t, itemX) != 1 {
		t.Fatalf("resend ran again: %+v, runs %d, version %d", r.Result, v.runs.Load(), v.version(t, itemX))
	}
}

// NFR-REL-002: with the database unreachable an asset command fails
// explicitly (FAILED_RETRYABLE UNAVAILABLE, mark cleared) instead of hanging.
func TestPoolDatabaseUnavailableFailsExplicitly(t *testing.T) {
	v := newEnv(t, 5*time.Second)
	down, err := pgxpool.NewWithConfig(context.Background(), v.f.Pool.Config())
	must(t, err)
	down.Close()
	p := runPool(t, v.executor(t, requestdb.New(down), nil), v.reg, down)
	r := submit(t, p, poolMove("u-1")).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE ||
		len(r.GetViews().GetPendingCleared()) != 1 {
		t.Fatalf("database down: %+v", r)
	}
}
