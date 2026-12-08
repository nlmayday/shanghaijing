package requestdb_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// P2-B03 测试先行：同一请求并发重放 100 次：只有一次业务提交，其余返回同一结果（TX-001）.
func TestReplay100TimesCommitsOnce(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	results := make([]tx.Reply, 100)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() { results[i] = v.e.Execute(ctx, moveCmd(t, charA, "same", itemX)) })
	}
	wg.Wait()
	replays := 0
	for i, r := range results {
		if r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || !proto.Equal(r.Result, results[0].Result) {
			t.Fatalf("reply %d = %v, want %v", i, r.Result, results[0].Result)
		}
		if r.Replayed {
			replays++
		}
	}
	if got := v.version(t, itemX); got != 1 || v.runs.Load() != 1 || replays != 99 || v.results(t, "same") != 1 {
		t.Errorf("item version %d, handler runs %d, replays %d, result rows %d; want 1, 1, 99, 1",
			got, v.runs.Load(), replays, v.results(t, "same"))
	}
}

// P2-B03 测试先行：数据库提交成功、响应前断开：用同一 request_id 重试返回已提交结果（TX-013）.
func TestCommittedThenDisconnectedRetryReturnsCommitted(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	lost := v.executor(t, faultStore{Store: v.store, mode: "lost"}, nil)
	first := lost.Execute(ctx, moveCmd(t, charA, "r-1", itemX)) // the reply never reaches the client
	if first.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("commit reply lost, result table says committed: %v", first.Result)
	}
	retry := v.e.Execute(ctx, moveCmd(t, charA, "r-1", itemX))
	if !retry.Replayed || !proto.Equal(retry.Result, first.Result) {
		t.Errorf("retry %v (replayed %v), want the committed result %v", retry.Result, retry.Replayed, first.Result)
	}
	if v.version(t, itemX) != 1 || v.runs.Load() != 1 {
		t.Errorf("version %d, runs %d; want 1, 1", v.version(t, itemX), v.runs.Load())
	}
}

// P2-B03 测试先行：请求结果随业务变更在同一事务写入；事务回滚时结果记录也不存在. The
// fault hits after the result row and the wallet entry were written, before
// the commit: instance version, balance, entries and the result row are all
// unchanged; the same request then commits all of them together.
func TestResultRowCommitsAndRollsBackWithTheChange(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	cur, err := wallet.CurrenciesFromRows([]map[string]any{{"id": "spirit_stone", "scope": "CHARACTER"}})
	must(t, err)
	ledger, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(v.f.Pool), Clock: clock.NewFake(t0),
		IDs: id.NewSequence(9000), Currencies: cur, TestAccounts: accountdb.New(v.f.Pool)})
	must(t, err)
	marks, err := ledger.TestMarks(ctx, walletA) // resolved before the transaction (wallet README)
	must(t, err)
	v.run = func(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
		if _, err := touch(ctx, w); err != nil {
			return tx.Outcome{}, err
		}
		posted, err := ledger.PostIn(ctx, walletdb.WithTx(w.Tx), marks, wallet.Posting{WalletID: walletA,
			Direction: wallet.Credit, Amount: 30, BusinessType: "TEST_SALE", BusinessID: w.Cmd.RequestID, Leg: "char:11:sale",
			Source: wallet.SourceStore, RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, ConfigHash: w.ConfigHash})
		w.AfterCommit(func() { ledger.Announce(posted) })
		return tx.Success(nil), err
	}
	faulty := v.executor(t, v.store, func(context.Context, tx.Command) error { return errors.New("injected") })
	r := faulty.Execute(ctx, moveCmd(t, charA, "r-1", itemX))
	if r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE {
		t.Errorf("fault before commit: %v", r.Result)
	}
	balance := func() int64 {
		var b int64
		must(t, v.f.Pool.QueryRow(ctx, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA).Scan(&b))
		return b
	}
	entries := func() int { return v.count(t, `SELECT count(*) FROM wallet_entries WHERE wallet_id = $1`, walletA) }
	if v.version(t, itemX) != 0 || balance() != 0 || entries() != 0 || v.results(t, "r-1") != 0 {
		t.Fatalf("after rollback: version %d, balance %d, entries %d, result rows %d; want all 0",
			v.version(t, itemX), balance(), entries(), v.results(t, "r-1"))
	}
	ok := v.e.Execute(ctx, moveCmd(t, charA, "r-1", itemX)).Result
	if ok.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || v.version(t, itemX) != 1 || balance() != 30 ||
		v.count(t, `SELECT count(*) FROM wallet_entries WHERE request_id = 'r-1' AND root_event_id = $1`, ok.GetRootEventId()) != 1 ||
		v.count(t, `SELECT count(*) FROM asset_requests WHERE request_id = 'r-1' AND root_event_id = $1`, ok.GetRootEventId()) != 1 {
		t.Errorf("commit: %v, version %d, balance %d", ok, v.version(t, itemX), balance())
	}
}

// P2-B03 测试先行：多对象加锁顺序固定：故意按相反顺序提交两条互相交叉的命令 1000 次，无死锁.
func TestCrossingCommandsNeverDeadlock(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	for i := range 1000 {
		var a, b tx.Reply
		var wg sync.WaitGroup
		wg.Go(func() { a = v.e.Execute(ctx, moveCmd(t, charA, fmt.Sprintf("a-%d", i), itemX, itemY)) })
		wg.Go(func() { b = v.e.Execute(ctx, moveCmd(t, charB, fmt.Sprintf("b-%d", i), itemY, itemX)) })
		wg.Wait()
		if a.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || b.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Fatalf("round %d: %v / %v", i, a.Result, b.Result)
		}
	}
	if x, y := v.version(t, itemX), v.version(t, itemY); x != 2000 || y != 2000 {
		t.Errorf("versions %d, %d; want 2000, 2000", x, y)
	}
}

// DEC-2026-168②（ISS-246）：账号级命令锁“账号 + 实例”，角色命令声明“实例 +
// 账号 + 角色”；两条交叉并发 300 轮不死锁，每轮两条都提交.
func TestAccountAndCharacterCrossingCommandsNeverDeadlock(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	const rounds = 300
	for i := range rounds {
		acct, err := tx.FromProto(tx.ScopeAccount, acctA, acctA, &pb.AssetCommand{RequestId: fmt.Sprintf("a-%d", i),
			Operation: opSettings, TargetIds: []string{strconv.FormatInt(itemX, 10)},
			Body: &pb.AssetCommand_SettingsWrite{SettingsWrite: &pb.SettingsWrite{}}}, t0, 0)
		must(t, err)
		split, err := tx.FromProto(tx.ScopeCharacter, charA, acctA, &pb.AssetCommand{RequestId: fmt.Sprintf("b-%d", i),
			Operation: opSplit, TargetIds: []string{strconv.FormatInt(itemX, 10)},
			Body: &pb.AssetCommand_StackSplit{StackSplit: &pb.StackSplit{}}}, t0, 0)
		must(t, err)
		var a, b tx.Reply
		var wg sync.WaitGroup
		wg.Go(func() { a = v.e.Execute(ctx, acct) })
		wg.Go(func() { b = v.e.Execute(ctx, split) })
		wg.Wait()
		if a.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || b.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Fatalf("round %d: %v / %v", i, a.Result, b.Result)
		}
	}
	if x := v.version(t, itemX); x != 2*rounds {
		t.Errorf("version %d, want %d", x, 2*rounds)
	}
}

// P2-B03 测试先行：锁超时：不改任何资产，返回可重试结果.
func TestLockTimeoutChangesNothingAndIsRetryable(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 300*time.Millisecond)
	ctx := context.Background()
	holder, err := v.f.Pool.Begin(ctx)
	must(t, err)
	_, err = holder.Exec(ctx, `SELECT 1 FROM items WHERE item_id = $1 FOR UPDATE`, itemY)
	must(t, err)
	r := v.e.Execute(ctx, moveCmd(t, charA, "r-1", itemX, itemY)).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_LOCK_TIMEOUT {
		t.Errorf("lock held elsewhere: %v", r)
	}
	if v.version(t, itemX) != 0 || v.version(t, itemY) != 0 || v.results(t, "r-1") != 0 || v.runs.Load() != 0 {
		t.Errorf("lock timeout changed something: versions %d %d, rows %d, runs %d",
			v.version(t, itemX), v.version(t, itemY), v.results(t, "r-1"), v.runs.Load())
	}
	must(t, holder.Rollback(ctx))
	if r := v.e.Execute(ctx, moveCmd(t, charA, "r-1", itemX, itemY)).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("same request after the lock was released: %v", r)
	}
}

// DEC-2026-162: no queueing while disconnected; after reconnecting the
// client queries. A fresh executor (as after a server restart) finds every
// final result exactly as first sent — SUCCESS and REJECTED alike, each
// clearing its pending mark — and NOT_FOUND with ASSET_REQUEST_UNKNOWN for
// a request that never committed, so it may be resent.
func TestQueryAfterReconnectFindsFinalResults(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	ok := v.e.Execute(ctx, moveCmd(t, charA, "r-ok", itemX)).Result
	v.run = func(context.Context, *tx.Work) (tx.Outcome, error) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil
	}
	rej := v.e.Execute(ctx, moveCmd(t, charA, "r-rej", itemX)).Result
	v.run = nil
	unknown := v.executor(t, faultStore{Store: v.store, mode: "fail"}, nil).Execute(ctx, moveCmd(t, charA, "r-unk", itemX)).Result
	if unknown.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN {
		t.Errorf("commit outcome unknown: %v", unknown)
	}
	after := v.executor(t, v.store, nil)
	for req, want := range map[string]*pb.AssetCommandResult{"r-ok": ok, "r-rej": rej} {
		q := after.Query(ctx, tx.Key{Scope: tx.ScopeCharacter, Actor: charA, RequestID: req})
		if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND || !proto.Equal(q.GetResult(), want) ||
			len(q.GetResult().GetViews().GetPendingCleared()) != 1 {
			t.Errorf("%s: %v, want FOUND %v", req, q, want)
		}
	}
	for _, req := range []string{"r-unk", "never"} {
		q := after.Query(ctx, tx.Key{Scope: tx.ScopeCharacter, Actor: charA, RequestID: req})
		if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND ||
			q.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN {
			t.Errorf("%s: %v", req, q)
		}
	}
	if v.version(t, itemX) != 1 {
		t.Errorf("version %d, want 1 (only r-ok committed)", v.version(t, itemX))
	}
}

// DEC-2026-163①: an account-level command keeps its result under the
// account; the same request_id from a character is a different request.
func TestAccountScopeResultsAreKeptApart(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	v.e.Execute(ctx, moveCmd(t, charA, "shared", itemX))
	acct, err := tx.FromProto(tx.ScopeAccount, acctA, acctA, &pb.AssetCommand{RequestId: "shared", Operation: opSettings,
		Body: &pb.AssetCommand_SettingsWrite{SettingsWrite: &pb.SettingsWrite{}}}, t0, 0)
	must(t, err)
	r := v.e.Execute(ctx, acct)
	if r.Replayed || r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("account command: %v (replayed %v)", r.Result, r.Replayed)
	}
	if n := v.count(t, `SELECT count(*) FROM account_asset_requests WHERE account_id = $1 AND request_id = 'shared'`, acctA); n != 1 {
		t.Errorf("account result rows %d, want 1", n)
	}
	q := v.e.Query(ctx, tx.Key{Scope: tx.ScopeAccount, Actor: acctA, RequestID: "shared"})
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND || !proto.Equal(q.GetResult(), r.Result) {
		t.Errorf("account query: %v", q)
	}
	if again := v.e.Execute(ctx, acct); !again.Replayed {
		t.Error("account command replay not served from the account table")
	}
}
