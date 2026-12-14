package commitpool

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

const (
	char    = int64(11)
	account = int64(7)
)

var epoch = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

// fakeExec answers Execute and Query from scripts.
type fakeExec struct {
	mu      sync.Mutex
	cmds    []tx.Command
	queries []tx.Key
	exec    func(tx.Command) tx.Reply
	query   func(tx.Key) *pb.AssetResultQueryReply
}

func (f *fakeExec) Execute(_ context.Context, c tx.Command) tx.Reply {
	f.mu.Lock()
	f.cmds = append(f.cmds, c)
	fn := f.exec
	f.mu.Unlock()
	if fn == nil {
		return tx.Reply{Result: &pb.AssetCommandResult{RequestId: c.RequestID, Result: pb.AssetResult_ASSET_RESULT_SUCCESS,
			Views: &pb.AssetViewSync{PendingCleared: []string{c.RequestID}}}}
	}
	return fn(c)
}

func (f *fakeExec) Query(_ context.Context, k tx.Key) *pb.AssetResultQueryReply {
	f.mu.Lock()
	f.queries = append(f.queries, k)
	fn := f.query
	f.mu.Unlock()
	if fn == nil {
		return &pb.AssetResultQueryReply{RequestId: k.RequestID, Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND,
			ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN}
	}
	return fn(k)
}

type fakeAccounts struct{ err error }

func (a fakeAccounts) AccountOf(context.Context, int64) (int64, error) { return account, a.err }

type fakeViews struct {
	mu     sync.Mutex
	kinds  [][]pb.AssetViewKind
	err    error
	stacks []*pb.StackView
}

func (v *fakeViews) ReadView(_ context.Context, c, acct int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.kinds = append(v.kinds, kinds)
	if v.err != nil {
		return nil, v.err
	}
	return &pb.AssetViewSync{Full: true, Wallets: []*pb.WalletView{{CurrencyId: "spirit_stone", Balance: c + acct}},
		Stacks: v.stacks}, nil
}

type scopes map[pb.AssetOperation]tx.Scope

func (s scopes) Lookup(op pb.AssetOperation) (tx.Handler, bool) {
	sc, ok := s[op]
	return tx.Handler{Operation: op, Scope: sc}, ok
}

const (
	opMove     = pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE
	opSettings = pb.AssetOperation_ASSET_OPERATION_SETTINGS_WRITE
)

type rig struct {
	p     *Pool
	exec  *fakeExec
	views *fakeViews
	slept []time.Duration
}

func newRig(t *testing.T, cfg Config, acc fakeAccounts) *rig {
	t.Helper()
	r := &rig{exec: &fakeExec{}, views: &fakeViews{}}
	p, err := New(cfg, Deps{Executor: r.exec, Accounts: acc, Views: r.views, Scopes: scopes{opMove: tx.ScopeCharacter, opSettings: tx.ScopeAccount},
		Clock: clock.NewFake(epoch), Sleep: r.sleep})
	if err != nil {
		t.Fatal(err)
	}
	r.p = p
	return r
}

func (r *rig) sleep(_ context.Context, d time.Duration) error {
	r.slept = append(r.slept, d)
	return nil
}

func baseCfg() Config {
	return Config{Workers: 2, QueueCap: 8, UnknownAttempts: 2, UnknownBackoff: 500 * time.Millisecond}
}

func cmdReq(req string, op pb.AssetOperation, targets ...string) Request {
	return Request{Character: char, RequestID: req, Tick: 5, ReceivedUnixMs: epoch.UnixMilli(),
		Command: &pb.AssetCommand{RequestId: req, Operation: op, TargetIds: targets}}
}

// await submits and runs the pool until done is called.
func (r *rig) await(t *testing.T, submit func(func(Reply)) error) Reply {
	t.Helper()
	ch := make(chan Reply, 1)
	if err := submit(func(rep Reply) { ch <- rep }); err != nil {
		t.Fatal(err)
	}
	r.p.drainOnce(context.Background())
	select {
	case rep := <-ch:
		return rep
	default:
		t.Fatal("done not called")
		return Reply{}
	}
}

// P2-B04: a command runs as one executor command on the character's lane,
// with the account resolved and the loop's reservations attached.
func TestCommandRunsOnTheExecutorWithAccountAndReservations(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	req := cmdReq("r-1", opMove, "101")
	req.Reserved = map[string]int64{"spirit_stone": 40}
	req.NPC = "npc_qh_smith" // ISS-306⑤: the loop's resolved npc_id rides along
	rep := r.await(t, func(done func(Reply)) error { return r.p.Submit(req, done) })
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("reply %+v", rep)
	}
	c := r.exec.cmds[0]
	if c.Scope != tx.ScopeCharacter || c.Actor != char || c.Account != account || c.Tick != 5 ||
		!slices.Equal(c.TargetIDs, []int64{101}) || c.Reserved["spirit_stone"] != 40 || !c.SubmittedAt.Equal(epoch) ||
		c.NPC != "npc_qh_smith" {
		t.Errorf("command %+v", c)
	}
	r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("s-1", opSettings), done) })
	if c := r.exec.cmds[1]; c.Scope != tx.ScopeAccount || c.Actor != account {
		t.Errorf("account command %+v", c)
	}
	if m := r.p.Metrics(); m.Results[pb.AssetResult_ASSET_RESULT_SUCCESS] != 2 || m.Transactions != 2 {
		t.Errorf("metrics %+v", m)
	}
}

// One character's commands run in submission order (character_asset_seq):
// they share one worker queue.
func TestOneCharactersCommandsKeepTheirOrder(t *testing.T) {
	r := newRig(t, Config{Workers: 4, QueueCap: 64, UnknownAttempts: 0, UnknownBackoff: time.Millisecond}, fakeAccounts{})
	var want []string
	for i := range 10 {
		id := "r-" + string(rune('a'+i))
		want = append(want, id)
		if err := r.p.Submit(cmdReq(id, opMove, "1"), func(Reply) {}); err != nil {
			t.Fatal(err)
		}
	}
	r.p.drainOnce(context.Background())
	var got []string
	for _, c := range r.exec.cmds {
		got = append(got, c.RequestID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("order %v", got)
	}
}

// P2-B04 测试先行：数据库超时：按 request_id 查询后再定；仍未知时返回 UNKNOWN.
func TestUnknownIsQueriedAgainBeforeItIsReported(t *testing.T) {
	unknown := func(c tx.Command) tx.Reply {
		return tx.Reply{Result: &pb.AssetCommandResult{RequestId: c.RequestID, Result: pb.AssetResult_ASSET_RESULT_UNKNOWN,
			ErrorCode: pb.ErrorCode_ERROR_CODE_TIMEOUT}}
	}
	r := newRig(t, baseCfg(), fakeAccounts{})
	r.exec.exec = unknown
	rep := r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("r-1", opMove, "1"), done) })
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN || len(r.exec.queries) != 2 ||
		!slices.Equal(r.slept, []time.Duration{500 * time.Millisecond, 500 * time.Millisecond}) {
		t.Fatalf("still unknown: %+v, %d queries, slept %v", rep.Result, len(r.exec.queries), r.slept)
	}
	if m := r.p.Metrics(); m.Results[pb.AssetResult_ASSET_RESULT_UNKNOWN] != 1 {
		t.Errorf("unknown not counted: %+v", m)
	}
	// Committed without a receipt (TX-017): the query finds the result.
	r.exec.query = func(k tx.Key) *pb.AssetResultQueryReply {
		return &pb.AssetResultQueryReply{RequestId: k.RequestID, Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND,
			Result: &pb.AssetCommandResult{RequestId: k.RequestID, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}
	}
	rep = r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("r-2", opMove, "1"), done) })
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("found result not used: %+v", rep.Result)
	}
}

// P2-B04 测试先行：数据库不可用：资产命令明确失败.
func TestNoTransactionFailuresAreExplicitResults(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{err: errors.New("db down")})
	rep := r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("r-1", opMove, "1"), done) })
	res := rep.Result
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE ||
		!slices.Contains(res.GetViews().GetPendingCleared(), "r-1") || len(r.exec.cmds) != 0 {
		t.Fatalf("account lookup failure: %+v", res)
	}
	r = newRig(t, baseCfg(), fakeAccounts{})
	rep = r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("", opMove, "1"), done) })
	if res := rep.Result; res.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL ||
		res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || len(r.exec.cmds) != 0 {
		t.Fatalf("no request_id: %+v", res)
	}
}

// P2-B05: views get their configuration-derived fields where they are
// assembled (never on the loop): view loads, command results and query
// results alike.
func TestViewsAreDecorated(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	r.p.d.Decorate = func(v *pb.AssetViewSync) {
		for _, s := range v.GetStacks() {
			s.NameKey = "loc." + s.GetTemplateId()
		}
	}
	stacked := func(req string) *pb.AssetCommandResult {
		return &pb.AssetCommandResult{RequestId: req, Result: pb.AssetResult_ASSET_RESULT_SUCCESS,
			Views: &pb.AssetViewSync{Stacks: []*pb.StackView{{StackId: "1", TemplateId: "sand"}}}}
	}
	r.exec.exec = func(c tx.Command) tx.Reply { return tx.Reply{Result: stacked(c.RequestID)} }
	r.exec.query = func(k tx.Key) *pb.AssetResultQueryReply {
		return &pb.AssetResultQueryReply{RequestId: k.RequestID, Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND,
			Result: stacked(k.RequestID)}
	}
	r.views.stacks = []*pb.StackView{{StackId: "2", TemplateId: "pill"}}
	rep := r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("r-1", opMove, "1"), done) })
	if got := rep.Result.GetViews().GetStacks()[0].GetNameKey(); got != "loc.sand" {
		t.Errorf("command result name key %q", got)
	}
	rep = r.await(t, func(done func(Reply)) error {
		return r.p.Submit(Request{Character: char, Query: &pb.AssetResultQuery{RequestId: "r-1"}}, done)
	})
	if got := rep.QueryReply.GetResult().GetViews().GetStacks()[0].GetNameKey(); got != "loc.sand" {
		t.Errorf("query result name key %q", got)
	}
	rep = r.await(t, func(done func(Reply)) error {
		return r.p.LoadView(Request{Character: char, View: &pb.AssetViewRequest{}}, done)
	})
	if got := rep.View.GetStacks()[0].GetNameKey(); got != "loc.pill" {
		t.Errorf("view name key %q", got)
	}
}

// A malformed body with a usable key and a loop's refusal go to the
// executor, which stores the final result: a resend gets the same answer
// and the result query finds it.
func TestMalformedAndRefusedCommandsReachTheExecutor(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("r-2", opMove, "x"), done) })
	far := cmdReq("r-3", opMove, "1")
	far.Refused = pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE
	r.await(t, func(done func(Reply)) error { return r.p.Submit(far, done) })
	if len(r.exec.cmds) != 2 {
		t.Fatalf("executed %d commands, want 2", len(r.exec.cmds))
	}
	if c := r.exec.cmds[0]; c.RequestID != "r-2" || c.Malformed == nil {
		t.Errorf("malformed body: %+v", c)
	}
	if c := r.exec.cmds[1]; c.RequestID != "r-3" || c.Refused != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		t.Errorf("refusal: %+v", c)
	}
}

func TestFullQueueIsBusy(t *testing.T) {
	r := newRig(t, Config{Workers: 1, QueueCap: 1, UnknownAttempts: 0, UnknownBackoff: time.Millisecond}, fakeAccounts{})
	if err := r.p.Submit(cmdReq("r-1", opMove, "1"), func(Reply) {}); err != nil {
		t.Fatal(err)
	}
	called := false
	if err := r.p.Submit(cmdReq("r-2", opMove, "1"), func(Reply) { called = true }); !errors.Is(err, ErrBusy) {
		t.Fatalf("full queue: %v", err)
	}
	r.p.drainOnce(context.Background())
	if called || r.p.Metrics().QueueFull != 1 {
		t.Errorf("refused request answered or not counted: %+v", r.p.Metrics())
	}
}

// Result queries look in the character's results, then the account's.
func TestQueryLooksInBothScopes(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	rep := r.await(t, func(done func(Reply)) error {
		return r.p.Submit(Request{Character: char, RequestID: "s-1", Query: &pb.AssetResultQuery{RequestId: "s-1"}}, done)
	})
	if len(r.exec.queries) != 2 || r.exec.queries[0] != (tx.Key{Scope: tx.ScopeCharacter, Actor: char, RequestID: "s-1"}) ||
		r.exec.queries[1] != (tx.Key{Scope: tx.ScopeAccount, Actor: account, RequestID: "s-1"}) {
		t.Fatalf("queries %+v", r.exec.queries)
	}
	if rep.QueryReply.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND {
		t.Errorf("reply %+v", rep.QueryReply)
	}
}

func TestNewRefusesBadConfigAndMissingParts(t *testing.T) {
	d := Deps{Executor: &fakeExec{}, Accounts: fakeAccounts{}, Views: &fakeViews{}, Scopes: scopes{}, Clock: clock.NewFake(epoch)}
	for _, c := range []Config{{}, {Workers: 2, QueueCap: 1, UnknownBackoff: time.Second}, {Workers: 1, QueueCap: 1, UnknownAttempts: -1,
		UnknownBackoff: time.Second}, {Workers: 1, QueueCap: 1}} {
		if _, err := New(c, d); err == nil {
			t.Errorf("config %+v accepted", c)
		}
	}
	if _, err := New(baseCfg(), Deps{}); err == nil {
		t.Error("missing dependencies accepted")
	}
}

// Run serves queued requests on its workers until the context ends.
func TestRunServesUntilCancelled(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { r.p.Run(ctx); close(stopped) }()
	got := make(chan Reply, 1)
	if err := r.p.Submit(cmdReq("r-1", opMove, "1"), func(rep Reply) { got <- rep }); err != nil {
		t.Fatal(err)
	}
	if rep := <-got; rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("reply %+v", rep)
	}
	cancel()
	<-stopped
}

// The default wait between UNKNOWN queries ends early with the context.
func TestDefaultSleepStopsWithTheContext(t *testing.T) {
	if err := sleep(context.Background(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleep(ctx, time.Hour); err == nil {
		t.Fatal("cancelled wait returned nil")
	}
}

// An UNKNOWN whose wait is cut short stays UNKNOWN; an unreadable account
// leaves a query in progress and fails a view load.
func TestUnreadableStateIsNeverAnAnswer(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	r.exec.exec = func(c tx.Command) tx.Reply {
		return tx.Reply{Result: &pb.AssetCommandResult{RequestId: c.RequestID, Result: pb.AssetResult_ASSET_RESULT_UNKNOWN}}
	}
	cut := func(context.Context, time.Duration) error { return context.Canceled }
	if res := r.p.settle(context.Background(), tx.Key{RequestID: "r-1"}, &pb.AssetCommandResult{RequestId: "r-1",
		Result: pb.AssetResult_ASSET_RESULT_UNKNOWN}); res.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN {
		t.Fatalf("settle %+v", res)
	}
	r.p.d.Sleep = cut
	if res := r.p.settle(context.Background(), tx.Key{RequestID: "r-1"}, &pb.AssetCommandResult{RequestId: "r-1",
		Result: pb.AssetResult_ASSET_RESULT_UNKNOWN}); res.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN || len(r.exec.queries) != 2 {
		t.Fatalf("cut wait queried again: %+v, %d queries", res, len(r.exec.queries))
	}
	down := newRig(t, baseCfg(), fakeAccounts{err: errors.New("db down")})
	q := down.await(t, func(done func(Reply)) error {
		return down.p.Submit(Request{Character: char, Query: &pb.AssetResultQuery{RequestId: "x"}}, done)
	})
	if q.QueryReply.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS {
		t.Errorf("query with the account unreadable: %+v", q.QueryReply)
	}
	v := down.await(t, func(done func(Reply)) error { return down.p.LoadView(Request{Character: char}, done) })
	if v.Err == nil {
		t.Error("view loaded without its account")
	}
}

func TestViewIsReadFromTheStore(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	kinds := []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}
	rep := r.await(t, func(done func(Reply)) error {
		return r.p.LoadView(Request{Character: char, View: &pb.AssetViewRequest{Kinds: kinds}}, done)
	})
	if rep.View.GetWallets()[0].GetBalance() != char+account || !slices.Equal(r.views.kinds[0], kinds) {
		t.Fatalf("view %+v", rep)
	}
	r.views.err = errors.New("db down")
	all := Request{Character: char, View: &pb.AssetViewRequest{}}
	rep = r.await(t, func(done func(Reply)) error { return r.p.LoadView(all, done) })
	if rep.Err == nil || rep.View != nil {
		t.Fatalf("failed read: %+v", rep)
	}
}
