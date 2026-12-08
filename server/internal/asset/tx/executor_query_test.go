package tx

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// recv waits for a value or fails the test instead of hanging.
func recv[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting")
	}
	var zero T
	return zero
}

// TX-013 / TX-017 at the executor: the commit's response is lost after the
// database committed — the executor finds the stored result and answers
// SUCCESS; when the commit did not happen it answers UNKNOWN (not stored,
// pending kept) and a later query says NOT_FOUND, so the client may resend.
func TestCommitOutcomeUnknownIsResolvedByLookup(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.s.commitMode = "lost"
	r := f.e.Execute(ctx, moveCmd(charA, "r-lost")).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || f.s.value("moved") != 1 {
		t.Errorf("committed but response lost: %v (moved %d)", r, f.s.value("moved"))
	}
	f.s.commitMode = "fail"
	r = f.e.Execute(ctx, moveCmd(charA, "r-fail")).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_TIMEOUT ||
		len(cleared(r)) != 0 {
		t.Errorf("commit outcome unknown: %v (pending must stay)", r)
	}
	q := f.e.Query(ctx, charKey("r-fail"))
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND {
		t.Errorf("query after an uncommitted UNKNOWN: %v", q)
	}
}

// P2-S07c contract (ISS-244): every final result — SUCCESS, REJECTED,
// FAILED_RETRYABLE, FAILED_FINAL — carries views with this request_id in
// pending_cleared, even when nothing else changed; UNKNOWN is not final and
// carries none. The original result replayed through a query carries it too.
func TestFinalResultsAlwaysClearPendingS07c(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	outs := map[string]func(context.Context, *Work) (Outcome, error){
		"ok":  func(context.Context, *Work) (Outcome, error) { return Success(nil), nil },
		"rej": func(context.Context, *Work) (Outcome, error) { return Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil },
		"fin": func(context.Context, *Work) (Outcome, error) {
			return FailFinal(pb.ErrorCode_ERROR_CODE_ASSET_TERMINAL), nil
		},
		"retry": func(context.Context, *Work) (Outcome, error) { return Outcome{}, errInjected },
	}
	for req, run := range outs {
		f.run = run
		r := f.e.Execute(ctx, moveCmd(charA, req)).Result
		if r.GetViews() == nil || !slices.Equal(cleared(r), []string{req}) {
			t.Errorf("%s (%v): views %v, want pending_cleared [%s]", req, r.GetResult(), r.GetViews(), req)
		}
		if req == "retry" {
			continue // not stored: nothing to replay
		}
		q := f.e.Query(ctx, charKey(req))
		if !slices.Equal(cleared(q.GetResult()), []string{req}) {
			t.Errorf("%s: replayed result %v lacks pending_cleared", req, q.GetResult())
		}
	}
	f.run = func(context.Context, *Work) (Outcome, error) { return Success(nil), nil }
	f.s.commitMode = "fail"
	if r := f.e.Execute(ctx, moveCmd(charA, "unk")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN ||
		len(cleared(r)) != 0 {
		t.Errorf("UNKNOWN must keep the pending mark: %v", r)
	}
}

// DEC-2026-162 and P2-S07b: the client does not queue while disconnected;
// after reconnecting it queries by request_id. FOUND carries the final
// result exactly as first sent (also for REJECTED), IN_PROGRESS while the
// command still runs or the store cannot answer, NOT_FOUND with
// ASSET_REQUEST_UNKNOWN for a request that never arrived.
func TestQueryAfterReconnect(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	q := f.e.Query(ctx, charKey("never"))
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND || q.GetRequestId() != "never" ||
		q.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN || q.GetResult() != nil {
		t.Errorf("never submitted: %v", q)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		close(entered)
		<-release
		w.Tx.(*memTx).stage("moved", 1)
		return Success(nil), nil
	}
	done := make(chan Reply)
	go func() { done <- f.e.Execute(ctx, moveCmd(charA, "r-1")) }() // the connection drops meanwhile
	recv(t, entered)
	q = f.e.Query(ctx, charKey("r-1"))
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS || q.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("while running: %v", q)
	}
	close(release)
	sent := recv(t, done).Result
	q = f.e.Query(ctx, charKey("r-1"))
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND || !proto.Equal(q.GetResult(), sent) ||
		q.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("after the commit: %v, want FOUND with %v", q, sent)
	}
	f.run = func(context.Context, *Work) (Outcome, error) { return Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil }
	rej := f.e.Execute(ctx, moveCmd(charA, "r-2")).Result
	if q = f.e.Query(ctx, charKey("r-2")); !proto.Equal(q.GetResult(), rej) {
		t.Errorf("rejected command query: %v", q)
	}
	f.s.failLookup = errInjected
	if q = f.e.Query(ctx, charKey("r-1")); q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS {
		t.Errorf("store unreadable: %v, want IN_PROGRESS (query again, never resend blind)", q)
	}
}

// P2-B03 测试先行：同一角色的资产命令按顺序号串行提交；不同角色并行.
func TestSameCharacterSerialOtherCharactersParallel(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	var mu sync.Mutex
	var order []string
	gate := map[string]chan struct{}{"a1": make(chan struct{}), "a2": make(chan struct{}), "b1": make(chan struct{})}
	started := make(chan string, 3)
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		mu.Lock()
		order = append(order, w.Cmd.RequestID)
		mu.Unlock()
		started <- w.Cmd.RequestID
		<-gate[w.Cmd.RequestID]
		return Success(nil), nil
	}
	replies := make(map[string]chan Reply)
	submit := func(actor int64, req string) {
		ch := make(chan Reply, 1)
		replies[req] = ch
		go func() { ch <- f.e.Execute(ctx, moveCmd(actor, req)) }()
	}
	submit(charA, "a1")
	if got := recv(t, started); got != "a1" {
		t.Fatalf("first started %s", got)
	}
	submit(charA, "a2")
	submit(charB, "b1")
	if got := recv(t, started); got != "b1" {
		t.Fatalf("another character must run while a1 holds its lane; started %s", got)
	}
	select {
	case got := <-started:
		t.Fatalf("%s started while a1 of the same character is running", got)
	case <-time.After(50 * time.Millisecond):
	}
	close(gate["a1"])
	if got := recv(t, started); got != "a2" {
		t.Fatalf("after a1 started %s", got)
	}
	close(gate["a2"])
	close(gate["b1"])
	a1, a2, b1 := recv(t, replies["a1"]), recv(t, replies["a2"]), recv(t, replies["b1"])
	if a1.Seq != 1 || a2.Seq != 2 || b1.Seq != 1 {
		t.Errorf("lane sequence numbers a1=%d a2=%d b1=%d, want 1 2 1", a1.Seq, a2.Seq, b1.Seq)
	}
	if !slices.Equal(order, []string{"a1", "b1", "a2"}) {
		t.Errorf("start order %v", order)
	}
}

// A command whose context ends while it waits for its lane fails
// retryable without running and without breaking the lane's order.
func TestQueuedCommandGivingUpKeepsLaneOrder(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	entered, release := make(chan struct{}, 3), make(chan struct{})
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		entered <- struct{}{}
		if w.Cmd.RequestID == "first" {
			<-release
		}
		return Success(nil), nil
	}
	first := make(chan Reply, 1)
	go func() { first <- f.e.Execute(ctx, moveCmd(charA, "first")) }()
	recv(t, entered)
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	gaveUp := f.e.Execute(short, moveCmd(charA, "impatient")).Result
	if gaveUp.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE {
		t.Errorf("gave up in the queue: %v", gaveUp)
	}
	third := make(chan Reply, 1)
	go func() { third <- f.e.Execute(ctx, moveCmd(charA, "third")) }()
	close(release)
	// The third command may queue before or after the lane drains, so its
	// sequence number is 3 or a fresh 1; never 2, the place of the one that gave up.
	if r1, r3 := recv(t, first), recv(t, third); r1.Seq != 1 || r3.Seq == 2 || r3.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("first seq %d, third seq %d %v", r1.Seq, r3.Seq, r3.Result)
	}
	if f.runs.Load() != 2 {
		t.Errorf("handler ran %d times, want 2 (the impatient one never ran)", f.runs.Load())
	}
}

// DEC-2026-163①: the same request_id from a character and from its
// account are different requests. Unregistered, scope-mismatched and
// malformed-body commands fail final and are stored like any FAILED_FINAL
// (00008): a resend replays the result and the result query finds it.
// Only a command without a usable key (no request_id) is not stored.
func TestAccountScopeAndRefusedCommands(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.e.Execute(ctx, moveCmd(charA, "dup"))
	acct, err := FromProto(ScopeAccount, acctA, acctA, &pb.AssetCommand{RequestId: "dup", Operation: opSettings,
		Body: &pb.AssetCommand_SettingsWrite{SettingsWrite: &pb.SettingsWrite{}}}, t0, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := f.e.Execute(ctx, acct)
	if r.Replayed || r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || f.s.value("settings") != 1 {
		t.Errorf("account command with a character's request_id: %v (replayed %v)", r.Result, r.Replayed)
	}
	if _, ok := f.s.row(Key{Scope: ScopeAccount, Actor: acctA, RequestID: "dup"}); !ok {
		t.Error("account result not stored under the account key")
	}
	wrongScope := moveCmd(charA, "ws")
	wrongScope.Operation = opSettings
	unregistered := moveCmd(charA, "ur")
	unregistered.Operation = pb.AssetOperation_ASSET_OPERATION_SHOP_BUY
	badBody, err := FromProto(ScopeCharacter, charA, acctA, &pb.AssetCommand{RequestId: "bb", Operation: opMove,
		TargetIds: []string{"x"}}, t0, 0)
	if !errors.Is(err, ErrInvalid) || badBody.Malformed == nil || badBody.Key != charKey("bb") {
		t.Fatalf("malformed body: %+v, %v", badBody, err)
	}
	runs := f.runs.Load()
	for name, c := range map[string]struct {
		cmd  Command
		code pb.ErrorCode
	}{"scope mismatch": {wrongScope, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		"unregistered":   {unregistered, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED},
		"malformed body": {badBody, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT}} {
		r := f.e.Execute(ctx, c.cmd).Result
		if r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL || r.GetErrorCode() != c.code {
			t.Errorf("%s: %v", name, r)
		}
		if _, ok := f.s.row(c.cmd.Key); !ok {
			t.Errorf("%s: not stored", name)
		}
		again := f.e.Execute(ctx, c.cmd)
		if !again.Replayed || !proto.Equal(again.Result, r) {
			t.Errorf("%s: resend %v (replayed %v), want the stored result", name, again.Result, again.Replayed)
		}
		if q := f.e.Query(ctx, c.cmd.Key); q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND {
			t.Errorf("%s: query %v, want FOUND", name, q)
		}
	}
	if n := f.runs.Load() - runs; n != 0 {
		t.Errorf("refused commands ran the handler %d times", n)
	}
	noKey := moveCmd(charA, "m")
	noKey.RequestID = ""
	r = f.e.Execute(ctx, noKey)
	if r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL ||
		r.Result.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("no request_id: %v", r.Result)
	}
	if _, ok := f.s.row(noKey.Key); ok {
		t.Error("no request_id: stored")
	}
}

// A command the map loop refuses (world precheck, a target held by another
// pending command) is stored as REJECTED through the executor, so a resend
// or a result query gets the same answer even from another loop; a request
// that already has a result keeps it.
func TestRefusedByLoopIsStored(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	c := moveCmd(charA, "far")
	c.Refused = pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE
	r := f.e.Execute(ctx, c)
	if r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED ||
		r.Result.GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE || f.runs.Load() != 0 {
		t.Fatalf("refused: %v (runs %d)", r.Result, f.runs.Load())
	}
	c.Refused = 0 // the resend passes the loop's checks now
	if again := f.e.Execute(ctx, c); !again.Replayed || !proto.Equal(again.Result, r.Result) || f.runs.Load() != 0 {
		t.Errorf("resend after a refusal: %v (replayed %v, runs %d)", again.Result, again.Replayed, f.runs.Load())
	}
	done := moveCmd(charA, "done")
	first := f.e.Execute(ctx, done).Result
	done.Refused = pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE
	if again := f.e.Execute(ctx, done); !again.Replayed || !proto.Equal(again.Result, first) {
		t.Errorf("refusal of a finished request: %v, want its stored result", again.Result)
	}
}

// P2-B03 测试先行（NFR-OBS-006）：每条命令的日志与事件带 request_id、根事件 ID、配置哈希、
// 服务端 tick. Events leave only after the commit; the sink adds the process
// configuration hash to each event envelope.
func TestEventsAndLogsCarryTraceFields(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	var after bool
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.Emit(telemetry.Event{Name: "asset.instance.moved", Class: telemetry.ClassBusiness})
		w.AfterCommit(func() { after = true })
		if len(f.rec.events()) != 0 {
			t.Error("event emitted before the commit")
		}
		return Success(nil), nil
	}
	r := f.e.Execute(ctx, moveCmd(charA, "r-obs")).Result
	evs := f.rec.events()
	if len(evs) != 1 || evs[0].RequestID != "r-obs" || evs[0].RootEventID != r.GetRootEventId() || evs[0].ServerTick != 42 ||
		evs[0].Character != charA || evs[0].Account != acctA || evs[0].OccurredUnixMs != t0.UnixMilli() || !after {
		t.Errorf("events %+v (after-commit hook ran %v)", evs, after)
	}
	log := f.log.String()
	for _, want := range []string{"request_id=r-obs", "root_event_id=" + r.GetRootEventId(), "config_hash=" + cfgHash,
		"tick=42", "status=SUCCESS", "operation=ITEM_MOVE"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.Emit(telemetry.Event{Name: "asset.instance.moved"})
		return Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil
	}
	f.e.Execute(ctx, moveCmd(charA, "r-rej"))
	if len(f.rec.events()) != 1 {
		t.Errorf("a rejected command emitted events: %+v", f.rec.events())
	}
	if !strings.Contains(f.log.String(), "error_code=BAG_FULL") {
		t.Errorf("rejection log lacks the error code:\n%s", f.log.String())
	}
}

// A client that saw another configuration is refused before the handler
// runs (ASSET_CONFIG_CHANGED); an empty hash means not stated.
func TestConfigHashChanged(t *testing.T) {
	f := newFx(t)
	stale := moveCmd(charA, "r-1")
	stale.ConfigHashSeen = "cfg-0"
	r := f.e.Execute(context.Background(), stale).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_CONFIG_CHANGED ||
		f.runs.Load() != 0 {
		t.Errorf("stale configuration: %v", r)
	}
	fresh := moveCmd(charA, "r-2")
	fresh.ConfigHashSeen = cfgHash
	if r := f.e.Execute(context.Background(), fresh).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("current configuration: %v", r)
	}
}

// Store failures before anything ran are retryable; a result stored by
// another process between lookup and commit wins.
func TestStoreFailuresAndRaces(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.s.failBegin = errInjected
	if r := f.e.Execute(ctx, moveCmd(charA, "r-1")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE ||
		r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("begin failure: %v", r)
	}
	f.s.failBegin, f.s.failLookup = nil, errInjected
	if r := f.e.Execute(ctx, moveCmd(charA, "r-1")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE ||
		r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE || f.runs.Load() != 0 {
		t.Errorf("lookup failure: %v", r)
	}
	f.s.failLookup = nil
	winner := f.e.Execute(ctx, moveCmd(charA, "w")).Result
	row, _ := f.s.row(charKey("w"))
	race := moveCmd(charA, "race")
	row.Key, row.RequestHash = race.Key, race.RequestHash
	f.s.dupOnSave = &row
	r := f.e.Execute(ctx, race)
	if !r.Replayed || !proto.Equal(r.Result, winner) || f.s.value("moved") != 1 {
		t.Errorf("lost the race to another process: %v (replayed %v, moved %d)", r.Result, r.Replayed, f.s.value("moved"))
	}
	f.s.failFinal = errInjected
	f.run = func(context.Context, *Work) (Outcome, error) { return Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil }
	if r := f.e.Execute(ctx, moveCmd(charA, "unsaved")).Result; r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_BAG_FULL {
		t.Errorf("rejection that could not be stored still answers: %v", r)
	}
}

func TestFromProto(t *testing.T) {
	body := &pb.AssetCommand{RequestId: "r", Operation: opMove, TargetIds: []string{"7", "9"}, ConfigHashSeen: "h"}
	c, err := FromProto(ScopeCharacter, charA, acctA, body, t0, 3)
	if err != nil || !slices.Equal(c.TargetIDs, []int64{7, 9}) || c.ConfigHashSeen != "h" || c.Tick != 3 ||
		c.RequestHash == "" || c.Key != charKey("r") {
		t.Fatalf("command %+v, %v", c, err)
	}
	other := proto.Clone(body).(*pb.AssetCommand)
	other.ClientBuild = "b2"
	if h, _ := HashCommand(other); h == c.RequestHash {
		t.Error("a different body hashes the same")
	}
	for name, b := range map[string]*pb.AssetCommand{
		"bad target": {RequestId: "r", Operation: opMove, TargetIds: []string{"x"}},
		"no op":      {RequestId: "r"},
		"no id":      {Operation: opMove},
		"long id":    {RequestId: strings.Repeat("r", 129), Operation: opMove},
		"nil":        nil,
	} {
		if _, err := FromProto(ScopeCharacter, charA, acctA, b, t0, 0); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := FromProto(ScopeAccount, charA, acctA, body, t0, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("account command whose actor is not the account: %v", err)
	}
	if s := Status("x"); s.Proto() != pb.AssetResult_ASSET_RESULT_UNSPECIFIED || s.Stored() {
		t.Error("unknown status")
	}
}
