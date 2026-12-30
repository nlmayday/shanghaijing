package loot_test

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-409 / TX-017: a pickup commits, the client's connection drops before
// the answer arrives, the client reconnects and asks by request_id alone
// (AssetResultQuery has no drop). The query must give the definite merged
// result: both picked drops SUCCESS and the drop the loop refused (never
// stored) "not processed", in the frame's order, with the bag views.
func TestPickupQueryAfterReconnectISS409(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(3100, 0))
	mat, equip := strconv.FormatInt(matDrop(3100), 10), strconv.FormatInt(equipDrop(3100), 10)
	order := []string{mat, "999999", equip} // 999999: refused by the loop's precheck, never sent on
	for _, d := range []int64{matDrop(3100), equipDrop(3100)} {
		r := pickReq(charA, "p-q", d)
		r.Order = order
		_ = v.pick(t, r) // the answer is lost with the connection
	}
	ctx := context.Background()
	q := v.exec.Query(ctx, tx.Key{Scope: tx.ScopeCharacter, Actor: charA, RequestID: "p-q"})
	if q.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND {
		t.Fatalf("query after reconnect: %v", q)
	}
	res := q.GetResult()
	var got [][2]string
	for _, p := range res.GetPickups() {
		got = append(got, [2]string{p.GetDropId(), p.GetResult().String() + " " + p.GetErrorCode().String()})
	}
	want := [][2]string{{mat, "ASSET_RESULT_SUCCESS ERROR_CODE_UNSPECIFIED"},
		{"999999", "ASSET_RESULT_FAILED_RETRYABLE ERROR_CODE_ASSET_REQUEST_UNKNOWN"},
		{equip, "ASSET_RESULT_SUCCESS ERROR_CODE_UNSPECIFIED"}}
	if !slices.Equal(got, want) {
		t.Fatalf("merged pickups %v, want %v", got, want)
	}
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || res.GetOperation() != pb.AssetOperation_ASSET_OPERATION_PICKUP ||
		res.GetRequestId() != "p-q" || res.GetCommittedAtUnixMs() == 0 || res.GetRootEventId() == "" {
		t.Errorf("merged result %s %s %q committed %d root %q", res.GetResult(), res.GetOperation(), res.GetRequestId(),
			res.GetCommittedAtUnixMs(), res.GetRootEventId())
	}
	if !inBag(res, matItem(3100)) || !inBag(res, equipItem(3100)) || len(res.GetGrants()) != 2 {
		t.Errorf("merged views or grants miss a drop: grants %v", res.GetGrants())
	}
	if !slices.Contains(res.GetViews().GetPendingCleared(), "p-q") {
		t.Error("merged result keeps the pending mark")
	}
	again := v.exec.Query(ctx, tx.Key{Scope: tx.ScopeCharacter, Actor: charA, RequestID: "p-q"})
	if !proto.Equal(again, q) {
		t.Error("a second query differs")
	}
	if q := v.exec.Query(ctx, tx.Key{Scope: tx.ScopeCharacter, Actor: charB, RequestID: "p-q"}); q.GetStatus() !=
		pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND {
		t.Errorf("another character sees the pickup: %v", q)
	}
}

// ISS-410: the asset views of a pickup result go through the same view
// decoration as every commit-pool answer (item class, allowed classes,
// store blocks: domain/inventory Catalog.Decorate), on the first answer
// and on a replay. Before the fix the pickup path had no decoration at
// all: the bag view of a picked weapon came without item_class.
func TestPickupResultViewsAreDecoratedISS410(t *testing.T) {
	t.Parallel()
	plain := newEnv(t)
	plain.settle(t, plan(3101, 0))
	if it := itemView(plain.pick(t, pickReq(charA, "p-1", equipDrop(3101))), equipItem(3101)); it == nil ||
		it.GetItemClass() != pb.ItemClass_ITEM_CLASS_UNSPECIFIED {
		t.Fatalf("undecorated kernel view %v", it)
	}
	decorated := 0
	v := newEnv(t, func(d *loot.Deps) {
		d.Decorate = func(s *pb.AssetViewSync) {
			decorated++
			for _, it := range s.GetItems() {
				it.ItemClass, it.AllowedClassIds = pb.ItemClass_ITEM_CLASS_EQUIPMENT, []string{"wly"}
			}
		}
	})
	v.settle(t, plan(3101, 0))
	for _, label := range []string{"first answer", "replay"} {
		it := itemView(v.pick(t, pickReq(charA, "p-1", equipDrop(3101))), equipItem(3101))
		if it.GetItemClass() != pb.ItemClass_ITEM_CLASS_EQUIPMENT || !slices.Equal(it.GetAllowedClassIds(), []string{"wly"}) {
			t.Errorf("%s: picked weapon view %v not decorated", label, it)
		}
	}
	if decorated != 2 {
		t.Errorf("decorated %d times, want 2", decorated)
	}
}

func itemView(res *pb.AssetCommandResult, item int64) *pb.ItemInstanceView {
	for _, it := range res.GetViews().GetItems() {
		if it.GetInstanceId() == strconv.FormatInt(item, 10) {
			return it
		}
	}
	return nil
}
