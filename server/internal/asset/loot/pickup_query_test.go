package loot

import (
	"slices"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-409 (总指挥裁定 2026-12-31): a result query by request_id merges the
// per-drop results of a pickup into one AssetCommandResult — every drop's
// status present, in PickupRequest.drop_ids order, a drop without a stored
// result reported as not processed (FAILED_RETRYABLE
// ASSET_REQUEST_UNKNOWN: the kernel never received it, nothing changed),
// never left out.

var qt0 = time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)

func orderOf(ids ...string) []*pb.PickupItemResult {
	out := make([]*pb.PickupItemResult, len(ids))
	for i, id := range ids {
		out[i] = &pb.PickupItemResult{DropId: id}
	}
	return out
}

func pickupReq(drop int64) lootplan.PickupRequest {
	return lootplan.PickupRequest{CharacterID: 11, RequestID: "p-1", DropID: drop, Tick: 1}
}

func sub(drop string, at time.Time, r *pb.AssetCommandResult) tx.SubResult {
	return tx.SubResult{SubKey: drop, CommittedAt: at, Result: r}
}

func items(res *pb.AssetCommandResult) [][3]string {
	var out [][3]string
	for _, p := range res.GetPickups() {
		out = append(out, [3]string{p.GetDropId(), p.GetResult().String(), p.GetErrorCode().String()})
	}
	return out
}

const (
	sOK   = "ASSET_RESULT_SUCCESS"
	sRej  = "ASSET_RESULT_REJECTED"
	sRetr = "ASSET_RESULT_FAILED_RETRYABLE"
	cNone = "ERROR_CODE_UNSPECIFIED"
	cTook = "ERROR_CODE_LOOT_ALREADY_PICKED"
	cUnk  = "ERROR_CODE_ASSET_REQUEST_UNKNOWN"
)

// Rules 1, 3, 4: every drop in request order; the one never stored is
// "not processed"; grants and views of the stored drops are merged and the
// merged result clears the request's pending mark.
func TestMergePickupsLaysOutEveryDropInOrder(t *testing.T) {
	order := orderOf("5", "9", "7")
	won := &pb.AssetCommandResult{RequestId: "p-1", Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: 20, RootEventId: "ev-5", Pickups: order,
		Grants: []*pb.RewardGrant{{RefId: "mat_a", Amount: 2}},
		Views:  &pb.AssetViewSync{Items: []*pb.ItemInstanceView{{InstanceId: "55"}}, PendingCleared: []string{"p-1"}}}
	took := &pb.AssetCommandResult{RequestId: "p-1", Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP,
		Result: pb.AssetResult_ASSET_RESULT_REJECTED, ErrorCode: pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED, Pickups: order,
		Views: &pb.AssetViewSync{PendingCleared: []string{"p-1"}}}
	// The store hands rows by sub key, not in request order.
	res := mergePickups("p-1", []tx.SubResult{sub("5", qt0, won), sub("9", qt0.Add(time.Millisecond), took)})
	want := [][3]string{{"5", sOK, cNone}, {"9", sRej, cTook}, {"7", sRetr, cUnk}}
	if got := items(res); !slices.Equal(got, want) {
		t.Fatalf("pickups %v, want %v", got, want)
	}
	if res.GetRequestId() != "p-1" || res.GetOperation() != pb.AssetOperation_ASSET_OPERATION_PICKUP ||
		res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("overall %s %s %s", res.GetOperation(), res.GetResult(), res.GetErrorCode())
	}
	if res.GetCommittedAtUnixMs() != 20 || res.GetRootEventId() != "ev-5" || len(res.GetGrants()) != 1 {
		t.Errorf("merged commit %d root %q grants %v", res.GetCommittedAtUnixMs(), res.GetRootEventId(), res.GetGrants())
	}
	if v := res.GetViews(); len(v.GetItems()) != 1 || !slices.Equal(v.GetPendingCleared(), []string{"p-1"}) {
		t.Errorf("merged views %v", v)
	}
	if len(won.GetPickups()) != 3 || won.GetPickups()[0].GetResult() != pb.AssetResult_ASSET_RESULT_UNSPECIFIED {
		t.Error("merge changed a stored result")
	}
}

// Without a success the whole request takes the first drop's failure (the
// asset.proto pickups rule), a not-processed first drop included.
func TestMergePickupsOverallIsTheFirstFailure(t *testing.T) {
	order := orderOf("7", "9")
	took := &pb.AssetCommandResult{RequestId: "p-2", Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED, Pickups: order}
	res := mergePickups("p-2", []tx.SubResult{sub("9", qt0, took)})
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN {
		t.Errorf("overall %s %s", res.GetResult(), res.GetErrorCode())
	}
	if !slices.Contains(res.GetViews().GetPendingCleared(), "p-2") {
		t.Errorf("merged result keeps the pending mark: %v", res.GetViews())
	}
}

// Results stored before the order was recorded (no pickups) are laid out
// by commit time, then drop ID; a stored drop the order does not list is
// added after the listed ones, never dropped.
func TestMergePickupsWithoutRecordedOrder(t *testing.T) {
	ok := func() *pb.AssetCommandResult {
		return &pb.AssetCommandResult{RequestId: "p-3", Result: pb.AssetResult_ASSET_RESULT_SUCCESS}
	}
	res := mergePickups("p-3", []tx.SubResult{sub("4", qt0.Add(time.Second), ok()), sub("8", qt0, ok()), sub("2", qt0.Add(time.Second), ok())})
	want := [][3]string{{"8", sOK, cNone}, {"2", sOK, cNone}, {"4", sOK, cNone}}
	if got := items(res); !slices.Equal(got, want) {
		t.Errorf("legacy order %v, want %v", got, want)
	}
	listed := ok()
	listed.Pickups = orderOf("3")
	res = mergePickups("p-3", []tx.SubResult{sub("3", qt0, listed), sub("6", qt0, ok())})
	want = [][3]string{{"3", sOK, cNone}, {"6", sOK, cNone}}
	if got := items(res); !slices.Equal(got, want) {
		t.Errorf("unlisted drop %v, want %v", got, want)
	}
}

// NewPickupCommand records the frame's drop order with the command; a
// drop the order does not list is a malformed request.
func TestNewPickupCommandRecordsTheOrder(t *testing.T) {
	r := pickupReq(9)
	r.Order = []string{"5", "9"}
	cmd, err := NewPickupCommand(r, 1, qt0)
	if err != nil || cmd.SubKey != "9" || !slices.Equal(cmd.SubKeyOrder, []string{"5", "9"}) {
		t.Fatalf("command %+v %v", cmd, err)
	}
	r.Order = []string{"5"}
	if _, err := NewPickupCommand(r, 1, qt0); err == nil {
		t.Error("order without the drop accepted")
	}
	r.Order = nil
	if cmd, err := NewPickupCommand(r, 1, qt0); err != nil || len(cmd.SubKeyOrder) != 0 {
		t.Errorf("no order: %+v %v", cmd, err)
	}
}
