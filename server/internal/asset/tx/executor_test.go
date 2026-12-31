package tx

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

var t0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

const (
	opMove     = pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE
	opSettings = pb.AssetOperation_ASSET_OPERATION_SETTINGS_WRITE
	charA      = int64(11)
	charB      = int64(12)
	acctA      = int64(1)
	cfgHash    = "cfg-1"
)

type recorder struct {
	mu  sync.Mutex
	evs []telemetry.Event
}

func (r *recorder) Emit(ev telemetry.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.evs = append(r.evs, ev)
	return nil
}

func (r *recorder) events() []telemetry.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.evs)
}

// fx is one executor over a memStore with a programmable handler.
type fx struct {
	s    *memStore
	e    *Executor
	reg  *Registry
	rec  *recorder
	log  *bytes.Buffer
	runs atomic.Int64
	// run is the ITEM_MOVE handler body; default stages "moved" +1 and succeeds.
	run func(ctx context.Context, w *Work) (Outcome, error)
	// locks is what the ITEM_MOVE handler declares.
	locks []LockKey
	clk   *clock.Fake
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{s: newMemStore(), reg: NewRegistry(), rec: &recorder{}, log: &bytes.Buffer{},
		locks: []LockKey{{ResItem, 7}}, clk: clock.NewFake(t0)}
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.Tx.(*memTx).stage("moved", 1)
		return Success(&pb.AssetViewSync{RemovedItemIds: []string{"7"}}), nil
	}
	move := Handler{Operation: opMove, Scope: ScopeCharacter, Events: []string{"asset.instance.moved"},
		Codes: []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
		Locks: func(Command) ([]LockKey, error) { return f.locks, nil },
		Run: func(ctx context.Context, w *Work) (Outcome, error) {
			f.runs.Add(1)
			return f.run(ctx, w)
		}}
	settings := Handler{Operation: opSettings, Scope: ScopeAccount, Events: []string{"settings.changed"},
		Locks: func(c Command) ([]LockKey, error) { return []LockKey{{ResAccount, c.Actor}}, nil },
		Run: func(_ context.Context, w *Work) (Outcome, error) {
			w.Tx.(*memTx).stage("settings", 1)
			return Success(nil), nil
		}}
	for _, h := range []Handler{move, settings} {
		if err := f.reg.Register(h); err != nil {
			t.Fatal(err)
		}
	}
	e, err := NewExecutor(Deps{Store: f.s, Registry: f.reg, Clock: f.clk, IDs: id.NewSequence(500),
		ConfigHash: func() string { return cfgHash }, Events: f.rec,
		Log:    slog.New(slog.NewTextHandler(&lockedWriter{buf: f.log}, nil)),
		Config: Config{CommitTimeout: time.Second, ResultRetention: 24 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	f.e = e
	return f
}

type lockedWriter struct {
	mu  sync.Mutex
	buf *bytes.Buffer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func moveCmd(actor int64, req string) Command {
	body := &pb.AssetCommand{RequestId: req, Operation: opMove, TargetIds: []string{"7"},
		Body: &pb.AssetCommand_ItemMove{ItemMove: &pb.ItemMove{}}}
	c, err := FromProto(ScopeCharacter, actor, acctA, body, t0, 42)
	if err != nil {
		panic(err)
	}
	return c
}

func charKey(req string) Key { return Key{Scope: ScopeCharacter, Actor: charA, RequestID: req} }

func cleared(r *pb.AssetCommandResult) []string { return r.GetViews().GetPendingCleared() }

func TestNewExecutorNeedsDependencies(t *testing.T) {
	ok := Deps{Store: newMemStore(), Registry: NewRegistry(), Clock: clock.NewFake(t0), IDs: id.NewSequence(1),
		ConfigHash: func() string { return "h" }, Config: Config{CommitTimeout: time.Second, ResultRetention: time.Hour}}
	if _, err := NewExecutor(ok); err != nil {
		t.Fatalf("complete deps refused: %v", err)
	}
	for name, mutate := range map[string]func(*Deps){
		"no store":         func(d *Deps) { d.Store = nil },
		"no config hash":   func(d *Deps) { d.ConfigHash = nil },
		"no timeout":       func(d *Deps) { d.Config.CommitTimeout = 0 },
		"no retention":     func(d *Deps) { d.Config.ResultRetention = 0 },
		"no registry":      func(d *Deps) { d.Registry = nil },
		"no id generator":  func(d *Deps) { d.IDs = nil },
		"no clock reading": func(d *Deps) { d.Clock = nil },
	} {
		d := ok
		mutate(&d)
		if _, err := NewExecutor(d); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// §19: each command declares its idempotency key, locks, events and codes;
// incomplete declarations are refused.
func TestRegistryDeclarations(t *testing.T) {
	r := NewRegistry()
	run := func(context.Context, *Work) (Outcome, error) { return Success(nil), nil }
	locks := func(Command) ([]LockKey, error) { return nil, nil }
	good := Handler{Operation: opMove, Scope: ScopeCharacter, Locks: locks, Run: run, Events: []string{"e"}}
	bad := map[string]Handler{
		"unspecified op": {Scope: ScopeCharacter, Locks: locks, Run: run, Events: []string{"e"}},
		"unknown op":     {Operation: 999, Scope: ScopeCharacter, Locks: locks, Run: run, Events: []string{"e"}},
		"no scope":       {Operation: opMove, Locks: locks, Run: run, Events: []string{"e"}},
		"no locks":       {Operation: opMove, Scope: ScopeCharacter, Run: run, Events: []string{"e"}},
		"no run":         {Operation: opMove, Scope: ScopeCharacter, Locks: locks, Events: []string{"e"}},
		"no events":      {Operation: opMove, Scope: ScopeCharacter, Locks: locks, Run: run},
		"bad code": {Operation: opMove, Scope: ScopeCharacter, Locks: locks, Run: run, Events: []string{"e"},
			Codes: []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_UNSPECIFIED}},
		// P2-B16: a command without events says so; it cannot also list some.
		"silent with events": {Operation: opMove, Scope: ScopeCharacter, Locks: locks, Run: run, Events: []string{"e"},
			NoEvents: true},
	}
	for name, h := range bad {
		if err := r.Register(h); err == nil {
			t.Errorf("%s: registered", name)
		}
	}
	if err := r.Register(good); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(good); err == nil {
		t.Error("second handler for the same operation registered")
	}
	acct := good
	acct.Operation, acct.Scope, acct.PerSubKey = opSettings, ScopeAccount, true
	if err := r.Register(acct); err != nil {
		t.Fatal(err)
	}
	silent := good
	silent.Operation, silent.Events, silent.NoEvents = pb.AssetOperation_ASSET_OPERATION_HOTBAR_WRITE, nil, true
	if err := r.Register(silent); err != nil {
		t.Fatalf("a declared event-less command: %v", err)
	}
	ds := r.Declarations()
	if len(ds) != 3 || ds[0].Operation != opMove || ds[1].Operation != opSettings {
		t.Fatalf("declarations %v", ds)
	}
	if ds[0].IdempotencyKey() != "(character_id, request_id)" || ds[1].IdempotencyKey() != "(account_id, request_id, sub_key)" {
		t.Errorf("idempotency keys %q, %q", ds[0].IdempotencyKey(), ds[1].IdempotencyKey())
	}
}

// P2-B03 测试先行：请求结果随业务变更在同一事务写入；同一 request_id 重放返回原结果（TX-013 离线）.
func TestSuccessStoresResultWithTheChangeAndReplays(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	first := f.e.Execute(ctx, moveCmd(charA, "r-1"))
	r := first.Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || r.GetRequestId() != "r-1" || r.GetOperation() != opMove ||
		r.GetCommittedAtUnixMs() != t0.UnixMilli() || r.GetRootEventId() == "" || first.Replayed {
		t.Fatalf("first result %v (replayed %v)", r, first.Replayed)
	}
	if !slices.Equal(cleared(r), []string{"r-1"}) || !slices.Equal(r.GetViews().GetRemovedItemIds(), []string{"7"}) {
		t.Errorf("views %v: want handler views plus pending_cleared [r-1]", r.GetViews())
	}
	row, ok := f.s.row(charKey("r-1"))
	if !ok || row.Status != StatusSuccess || row.ErrorCode != "" || row.Operation != "ITEM_MOVE" ||
		row.RootEventID != r.GetRootEventId() || row.ConfigHash != cfgHash || !row.RetainUntil.Equal(t0.Add(24*time.Hour)) {
		t.Fatalf("stored row %+v (%v)", row, ok)
	}
	again := f.e.Execute(ctx, moveCmd(charA, "r-1"))
	if !again.Replayed || !proto.Equal(again.Result, r) {
		t.Errorf("replay %v (replayed %v), want the stored result", again.Result, again.Replayed)
	}
	if f.runs.Load() != 1 || f.s.value("moved") != 1 {
		t.Errorf("handler ran %d times, moved %d; want 1 and 1", f.runs.Load(), f.s.value("moved"))
	}
}

// DEC-2026-144②: same request_id, different body: refused, not stored, the
// first result untouched.
func TestSameRequestIDOtherBodyIsReused(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.e.Execute(ctx, moveCmd(charA, "r-1"))
	other := moveCmd(charA, "r-1")
	other.Body.TargetIds = []string{"8"}
	other.RequestHash, _ = HashCommand(other.Body)
	got := f.e.Execute(ctx, other).Result
	if got.GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED || got.GetErrorCode() != pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED {
		t.Errorf("other body: %v", got)
	}
	if row, _ := f.s.row(charKey("r-1")); row.Status != StatusSuccess || f.runs.Load() != 1 {
		t.Errorf("first result %+v, runs %d", row, f.runs.Load())
	}
}

// P2-B03 测试先行：同一请求并发重放 100 次：只有一次业务提交，其余返回同一结果（TX-001，离线）.
func TestConcurrentReplaysCommitOnce(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	results := make([]*pb.AssetCommandResult, 100)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() { results[i] = f.e.Execute(ctx, moveCmd(charA, "same")).Result })
	}
	wg.Wait()
	for i, r := range results {
		if !proto.Equal(r, results[0]) || r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Fatalf("result %d = %v, want %v", i, r, results[0])
		}
	}
	if f.runs.Load() != 1 || f.s.value("moved") != 1 || f.s.rowCount() != 1 {
		t.Errorf("runs %d, moved %d, rows %d; want 1, 1, 1", f.runs.Load(), f.s.value("moved"), f.s.rowCount())
	}
}

// ISS-244: every final result, including REJECTED and FAILED_FINAL without
// views, clears its pending mark; both are stored (persist README §8.4) and
// leave the business state untouched.
func TestRejectedAndFinalAreStoredAndClearPending(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	for req, out := range map[string]Outcome{
		"r-rej": Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL),
		"r-fin": FailFinal(pb.ErrorCode_ERROR_CODE_ASSET_TERMINAL),
	} {
		f.run = func(_ context.Context, w *Work) (Outcome, error) {
			w.Tx.(*memTx).stage("moved", 1)
			return out, nil
		}
		r := f.e.Execute(ctx, moveCmd(charA, req)).Result
		if r.GetResult() != out.Status.Proto() || r.GetErrorCode() != out.Code || r.GetCommittedAtUnixMs() != 0 ||
			r.GetRootEventId() != "" || !slices.Equal(cleared(r), []string{req}) {
			t.Errorf("%s: result %v", req, r)
		}
		row, ok := f.s.row(charKey(req))
		if !ok || row.Status != out.Status || row.ErrorCode != out.Code.String()[len("ERROR_CODE_"):] || row.RootEventID != "" {
			t.Errorf("%s: stored %+v (%v)", req, row, ok)
		}
		if again := f.e.Execute(ctx, moveCmd(charA, req)); !again.Replayed || !proto.Equal(again.Result, r) {
			t.Errorf("%s: replay %v", req, again.Result)
		}
	}
	if f.s.value("moved") != 0 {
		t.Errorf("rejected commands changed business state: %d", f.s.value("moved"))
	}
}

// P2-B03 测试先行：事务回滚时结果记录也不存在（故障注入：结果已写入、提交之前失败）.
func TestFailureBeforeCommitLeavesNoResultAndNoChange(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.e.d.BeforeCommit = func(context.Context, Command) error { return errInjected }
	r := f.e.Execute(ctx, moveCmd(charA, "r-1")).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INTERNAL {
		t.Errorf("fault before commit: %v", r)
	}
	if _, ok := f.s.row(charKey("r-1")); ok || f.s.value("moved") != 0 {
		t.Fatalf("rolled back command left a result row (%v) or a change (%d)", ok, f.s.value("moved"))
	}
	f.e.d.BeforeCommit = nil
	f.run = func(context.Context, *Work) (Outcome, error) { return Outcome{}, errInjected }
	if r := f.e.Execute(ctx, moveCmd(charA, "r-1")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE {
		t.Errorf("handler error: %v", r)
	}
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.Tx.(*memTx).stage("moved", 1)
		return Success(nil), nil
	}
	if r := f.e.Execute(ctx, moveCmd(charA, "r-1")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("same request_id after a retryable failure: %v", r)
	}
	if f.s.value("moved") != 1 {
		t.Errorf("moved %d, want 1", f.s.value("moved"))
	}
}

// P2-B03 测试先行：多对象加锁顺序固定（类型序，同类型按稳定 ID 升序，各取一次）.
func TestLocksTakenInGlobalOrder(t *testing.T) {
	f := newFx(t)
	f.locks = []LockKey{{ResWallet, 5}, {ResItem, 9}, {ResReceive, 2}, {ResItem, 3}, {ResCharacter, charA}, {ResWallet, 5}}
	if r := f.e.Execute(context.Background(), moveCmd(charA, "r-1")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal(r)
	}
	want := []LockKey{{ResCharacter, charA}, {ResItem, 3}, {ResItem, 9}, {ResWallet, 5}, {ResReceive, 2}}
	if got := f.s.locks[len(f.s.locks)-1]; !slices.Equal(got, want) {
		t.Errorf("lock order %v, want %v", got, want)
	}
	f.locks = []LockKey{{ResItem, 0}}
	if r := f.e.Execute(context.Background(), moveCmd(charA, "r-2")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL ||
		r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("invalid lock key: %v", r)
	}
}

// DEC-2026-168②（ISS-246）：加锁顺序 账号 → 角色 → 实例，同类按 ID 升序.
func TestLockOrderAccountThenCharacterThenInstance(t *testing.T) {
	got := SortLocks([]LockKey{{ResItem, 2}, {ResCharacter, 12}, {ResAccount, 3}, {ResItem, 1}, {ResCharacter, 11},
		{ResAccount, 1}, {ResWallet, 4}})
	want := []LockKey{{ResAccount, 1}, {ResAccount, 3}, {ResCharacter, 11}, {ResCharacter, 12}, {ResItem, 1},
		{ResItem, 2}, {ResWallet, 4}}
	if !slices.Equal(got, want) {
		t.Errorf("lock order %v, want %v", got, want)
	}
	f := newFx(t)
	f.locks = []LockKey{{ResItem, 1}, {ResAccount, acctA}, {ResCharacter, charA}}
	if r := f.e.Execute(context.Background(), moveCmd(charA, "r-1")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal(r)
	}
	if got := f.s.locks[len(f.s.locks)-1]; !slices.Equal(got, []LockKey{{ResAccount, acctA}, {ResCharacter, charA}, {ResItem, 1}}) {
		t.Errorf("executor lock order %v", got)
	}
}

// P2-B03 测试先行：锁超时：不改任何资产，返回可重试结果.
func TestLockTimeoutIsRetryableAndChangesNothing(t *testing.T) {
	f := newFx(t)
	f.s.lockErr = fmt.Errorf("wait: %w", ErrLockTimeout)
	r := f.e.Execute(context.Background(), moveCmd(charA, "r-1")).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_LOCK_TIMEOUT {
		t.Errorf("lock timeout: %v", r)
	}
	if _, ok := f.s.row(charKey("r-1")); ok || f.runs.Load() != 0 || f.s.value("moved") != 0 {
		t.Errorf("lock timeout stored a result (%v), ran the handler %d times or changed state", ok, f.runs.Load())
	}
	f.s.lockErr = nil
	f.run = func(ctx context.Context, w *Work) (Outcome, error) {
		<-ctx.Done() // a row lock wait inside the handler outlives the commit timeout
		return Outcome{}, ctx.Err()
	}
	f.e.d.Config.CommitTimeout = 20 * time.Millisecond
	if r := f.e.Execute(context.Background(), moveCmd(charA, "r-2")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE ||
		r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_LOCK_TIMEOUT {
		t.Errorf("deadline inside the handler: %v", r)
	}
}

// §17: an invariant failure freezes the path with FAILED_FINAL, stored.
func TestInvariantFailureIsFinal(t *testing.T) {
	f := newFx(t)
	f.run = func(context.Context, *Work) (Outcome, error) {
		return Outcome{}, fmt.Errorf("two places: %w", ErrInvariant)
	}
	r := f.e.Execute(context.Background(), moveCmd(charA, "r-1")).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_INVARIANT_FROZEN {
		t.Errorf("invariant: %v", r)
	}
	if row, ok := f.s.row(charKey("r-1")); !ok || row.Status != StatusFinal {
		t.Errorf("invariant failure not stored: %+v", row)
	}
}
