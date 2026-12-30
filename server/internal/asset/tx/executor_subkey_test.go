package tx

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-409: a per-sub-key command (pickup: one result per drop) is queried
// by request_id alone (AssetResultQuery has no sub key). The executor
// finds every sub-key result of the request and lets the handler merge
// them; while any sub key still runs the request is IN_PROGRESS; every
// other command keeps its single-row behaviour.

const opPickup = pb.AssetOperation_ASSET_OPERATION_PICKUP

// subFx adds a PICKUP-like per-sub-key handler to fx; merged records what
// the merge function was handed.
type subFx struct {
	*fx
	merged [][]SubResult
	// pickRun is the per-sub-key handler body (default: success).
	pickRun func(ctx context.Context, w *Work) (Outcome, error)
}

func newSubFx(t *testing.T) *subFx {
	t.Helper()
	f := &subFx{fx: newFx(t)}
	f.pickRun = func(context.Context, *Work) (Outcome, error) { return Success(nil), nil }
	h := Handler{Operation: opPickup, Scope: ScopeCharacter, PerSubKey: true, ServerOnly: true,
		Events: []string{"loot.instance.picked"},
		Locks:  func(c Command) ([]LockKey, error) { return []LockKey{{ResCharacter, c.Actor}}, nil },
		Run:    func(ctx context.Context, w *Work) (Outcome, error) { return f.pickRun(ctx, w) },
		MergeSubKeys: func(req string, subs []SubResult) *pb.AssetCommandResult {
			f.merged = append(f.merged, subs)
			out := &pb.AssetCommandResult{RequestId: req, Operation: opPickup, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}
			for _, s := range subs {
				out.Pickups = append(out.Pickups, &pb.PickupItemResult{DropId: s.SubKey, Result: s.Result.GetResult()})
			}
			return out
		}}
	if err := f.reg.Register(h); err != nil {
		t.Fatal(err)
	}
	return f
}

func subCmd(t *testing.T, req, drop string, order ...string) Command {
	t.Helper()
	c, err := NewServerCommand(ScopeCharacter, charA, acctA, opPickup, req, &pb.PickupRequest{DropIds: []string{drop}}, t0)
	if err != nil {
		t.Fatal(err)
	}
	c.SubKey, c.SubKeyOrder = drop, order
	return c
}

// Every stored sub-key result reaches the merge, and the merged result is
// FOUND; the stored result of each sub key records the request's sub-key
// order (Command.SubKeyOrder) for the merge to lay the results out.
func TestQueryMergesSubKeyResultsISS409(t *testing.T) {
	f := newSubFx(t)
	ctx := context.Background()
	order := []string{"9", "5", "7"}
	for _, d := range []string{"9", "5"} {
		if r := f.e.Execute(ctx, subCmd(t, "p-1", d, order...)).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Fatalf("drop %s: %v", d, r)
		}
	}
	q := f.e.Query(ctx, charKey("p-1"))
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND || q.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED ||
		q.GetRequestId() != "p-1" {
		t.Fatalf("query by request_id: %v", q)
	}
	if len(f.merged) != 1 || len(f.merged[0]) != 2 {
		t.Fatalf("merge saw %v, want both drops", f.merged)
	}
	for _, s := range f.merged[0] {
		var ids []string
		for _, p := range s.Result.GetPickups() {
			ids = append(ids, p.GetDropId())
		}
		if !slices.Equal(ids, order) {
			t.Errorf("drop %s stored order %v, want %v", s.SubKey, ids, order)
		}
		if s.CommittedAt.IsZero() {
			t.Errorf("drop %s: no commit time", s.SubKey)
		}
	}
	if got := q.GetResult().GetPickups(); len(got) != 2 {
		t.Errorf("merged pickups %v", got)
	}
	if q := f.e.Query(ctx, charKey("p-none")); q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND ||
		q.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN {
		t.Errorf("request without any result: %v", q)
	}
}

// Rule 2: while one sub key of the request is still being executed, the
// request is IN_PROGRESS (no partial result), even if others are stored.
func TestQuerySubKeyInFlightIsInProgressISS409(t *testing.T) {
	f := newSubFx(t)
	ctx := context.Background()
	f.e.Execute(ctx, subCmd(t, "p-1", "9", "9", "5"))
	entered, release := make(chan struct{}), make(chan struct{})
	f.pickRun = func(context.Context, *Work) (Outcome, error) {
		close(entered)
		<-release
		return Success(nil), nil
	}
	done := make(chan Reply)
	go func() { done <- f.e.Execute(ctx, subCmd(t, "p-1", "5", "9", "5")) }()
	recv(t, entered)
	q := f.e.Query(ctx, charKey("p-1"))
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS || q.GetResult() != nil {
		t.Errorf("one drop in flight: %v", q)
	}
	close(release)
	recv(t, done)
	if q := f.e.Query(ctx, charKey("p-1")); q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND {
		t.Errorf("after the last drop: %v", q)
	}
}

// A store that cannot list the sub-key results answers IN_PROGRESS (ask
// again), never NOT_FOUND (which would invite a resend).
func TestQuerySubKeysUnreadableISS409(t *testing.T) {
	f := newSubFx(t)
	ctx := context.Background()
	f.e.Execute(ctx, subCmd(t, "p-1", "9", "9"))
	f.s.failSubs = errInjected
	if q := f.e.Query(ctx, charKey("p-1")); q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS {
		t.Errorf("store unreadable: %v", q)
	}
}

// Rule 5: a command without sub keys keeps today's answers — FOUND with
// the stored row as is, NOT_FOUND when it has none — and never reaches a
// merge, even next to a per-sub-key request.
func TestQueryWithoutSubKeysUnchangedISS409(t *testing.T) {
	f := newSubFx(t)
	ctx := context.Background()
	sent := f.e.Execute(ctx, moveCmd(charA, "m-1")).Result
	f.e.Execute(ctx, subCmd(t, "p-1", "9", "9"))
	q := f.e.Query(ctx, charKey("m-1"))
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND || !proto.Equal(q.GetResult(), sent) {
		t.Errorf("plain command: %v, want %v", q, sent)
	}
	if q := f.e.Query(ctx, charKey("m-2")); q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND {
		t.Errorf("plain command never sent: %v", q)
	}
	if len(f.merged) != 0 {
		t.Errorf("merge called for a plain command: %v", f.merged)
	}
	// A sub key's own key still finds its own row (the executor's replay).
	k := charKey("p-1")
	k.SubKey = "9"
	if q := f.e.Query(ctx, k); q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND || len(f.merged) != 0 {
		t.Errorf("query with the sub key: %v", q)
	}
}

// Without SubKeyOrder the stored result carries no pickups (as before).
func TestNoSubKeyOrderStoresNoPickupsISS409(t *testing.T) {
	f := newSubFx(t)
	ctx := context.Background()
	r := f.e.Execute(ctx, subCmd(t, "p-1", "9")).Result
	if len(r.GetPickups()) != 0 {
		t.Errorf("pickups without an order: %v", r.GetPickups())
	}
}
