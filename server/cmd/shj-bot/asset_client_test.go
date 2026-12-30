package main

import (
	"slices"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Unit tests of the asset command client (P2-D11): command shapes and the
// asset command latency quantiles in the run output.

func TestAssetTrackerLatencyPerOperation(t *testing.T) {
	st := newStats()
	tr := newAssetTracker()
	t0 := time.Unix(100, 0)
	tr.track("r1", pb.AssetOperation_ASSET_OPERATION_SHOP_BUY, t0)
	tr.track("r2", pb.AssetOperation_ASSET_OPERATION_SHOP_SELL, t0)
	ok := tr.settle(&pb.AssetCommandResult{RequestId: "r1", Result: pb.AssetResult_ASSET_RESULT_SUCCESS}, "r1", t0.Add(40*time.Millisecond), st)
	if !ok {
		t.Fatal("tracked result not settled")
	}
	// a replayed answer of the same request is not timed again
	if tr.settle(&pb.AssetCommandResult{RequestId: "r1", Result: pb.AssetResult_ASSET_RESULT_SUCCESS}, "r1", t0.Add(time.Second), st) {
		t.Fatal("second answer of r1 settled again")
	}
	tr.settle(&pb.AssetCommandResult{RequestId: "r2", Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED}, "", t0.Add(90*time.Millisecond), st)
	sum := st.summary()
	if q := sum.Latency[classAsset]; q.Count != 2 || q.P50Ms != 40 || q.MaxMs != 90 {
		t.Fatalf("asset latency %+v", q)
	}
	if q := sum.Latency[classAsset+".shop_buy"]; q.Count != 1 || q.P99Ms != 40 {
		t.Fatalf("shop_buy latency %+v", q)
	}
	if sum.Counters["asset.shop_buy.SUCCESS"] != 1 || sum.Counters["asset.shop_sell.REJECTED"] != 1 ||
		sum.Counters["asset_code.SHOP_PRICE_CHANGED"] != 1 {
		t.Fatalf("counters %v", sum.Counters)
	}
	if tr.pending() != 0 {
		t.Fatalf("pending %d", tr.pending())
	}
}

func TestAssetTrackerExpire(t *testing.T) {
	st := newStats()
	tr := newAssetTracker()
	t0 := time.Unix(100, 0)
	tr.track("old", pb.AssetOperation_ASSET_OPERATION_PICKUP, t0)
	tr.track("new", pb.AssetOperation_ASSET_OPERATION_PICKUP, t0.Add(10*time.Second))
	gone := tr.expire(t0.Add(16*time.Second), 15*time.Second, st)
	if !slices.Equal(gone, []string{"old"}) || tr.pending() != 1 {
		t.Fatalf("expired %v pending %d", gone, tr.pending())
	}
	if st.summary().Counters["error.asset_unanswered"] != 1 {
		t.Fatal("unanswered not counted as an error")
	}
}

func TestAssetCommandBuilders(t *testing.T) {
	refs := []itemRef{{id: "i1", amount: 1, version: 3}, {id: "s2", amount: 5, version: 9}}
	sell := sellCommand(refs, 120, 1, 77)
	if sell.GetOperation() != pb.AssetOperation_ASSET_OPERATION_SHOP_SELL || !slices.Equal(sell.GetTargetIds(), []string{"i1", "s2"}) ||
		len(sell.GetExpectedVersions()) != 2 || sell.GetExpectedVersions()[1].GetVersion() != 9 ||
		sell.GetShopSell().GetExpectedTotal() != 120 || sell.GetShopSell().GetAcknowledgedEvictCount() != 1 ||
		sell.GetShopSell().GetNpcEntityId() != 77 || sell.GetShopSell().GetItems()[1].GetAmount() != 5 {
		t.Fatalf("sell %v", sell)
	}
	dep := depositCommand(pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, refs[:1], 5)
	if dep.GetOperation() != pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_DEPOSIT || dep.GetTargetIds()[0] != "i1" ||
		dep.GetWarehouseDeposit().GetWarehouse() != pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE || dep.GetWarehouseDeposit().GetNpcEntityId() != 5 {
		t.Fatalf("deposit %v", dep)
	}
	wd := withdrawCommand(pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, refs[:1], 5)
	if wd.GetOperation() != pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_WITHDRAW || wd.GetWarehouseWithdraw().GetItems()[0].GetItemId() != "i1" ||
		wd.GetExpectedVersions()[0].GetVersion() != 3 {
		t.Fatalf("withdraw %v", wd)
	}
	buy := buyCommand("shop", &pb.ShopOffer{OfferId: "o", OfferVersion: 2, UnitPrice: 10, CurrencyId: "SPIRIT_STONE"}, 3, 9)
	if b := buy.GetShopBuy(); buy.GetOperation() != pb.AssetOperation_ASSET_OPERATION_SHOP_BUY || b.GetExpectedPrice() != 30 ||
		b.GetQuantity() != 3 || b.GetOfferVersion() != 2 || b.GetShopId() != "shop" || b.GetNpcEntityId() != 9 || len(buy.GetTargetIds()) != 0 {
		t.Fatalf("buy %v", buy)
	}
	eq := equipCommand(&pb.ItemInstanceView{InstanceId: "e", SlotId: "weapon", Version: 4})
	if eq.GetItemEquip().GetEquipSlot() != "weapon" || eq.GetTargetIds()[0] != "e" || eq.GetExpectedVersions()[0].GetVersion() != 4 {
		t.Fatalf("equip %v", eq)
	}
	env := wrapAsset(eq, "rid", "hash", "build")
	if env.GetRequestId() != "rid" || env.GetAssetCommand().GetRequestId() != "rid" || env.GetAssetCommand().GetConfigHashSeen() != "hash" ||
		env.GetAssetCommand().GetClientBuild() != "build" {
		t.Fatalf("envelope %v", env)
	}
	if p := pickupEnvelope("p", "d1", "d2"); p.GetRequestId() != "p" || !slices.Equal(p.GetPickupRequest().GetDropIds(), []string{"d1", "d2"}) {
		t.Fatalf("pickup %v", p)
	}
	if q := queryEnvelope("r"); q.GetAssetResultQuery().GetRequestId() != "r" || q.GetRequestId() == "" || q.GetRequestId() == "r" {
		t.Fatalf("query %v", q)
	}
}

// The server refuses a piece whose growth node is above the wearer's
// (EQUIP_REQUIREMENT_UNMET); the loot script does not try it.
func TestWearableSkipsPieceAboveNode(t *testing.T) {
	bag := func(id string, node uint32) *pb.ItemInstanceView {
		return &pb.ItemInstanceView{InstanceId: id, SlotId: "ring", Node: node, Location: pb.ItemLocation_ITEM_LOCATION_BAG,
			ItemClass: pb.ItemClass_ITEM_CLASS_EQUIPMENT}
	}
	a := &actor{c: &ch1State{node: 2, items: map[string]*pb.ItemInstanceView{"a": bag("a", 3), "b": bag("b", 2)}},
		s: &session{st: worldState{classID: "qmj"}}}
	if w := a.wearable(); w.GetInstanceId() != "b" {
		t.Fatalf("wearable %v", w.GetInstanceId())
	}
}

// An item view without its derived fields (item_class unset, as a
// pickup result's view arrives) is not trusted: its class limits are
// unknown until the next full view.
func TestWearableSkipsUndecoratedItem(t *testing.T) {
	raw := &pb.ItemInstanceView{InstanceId: "w", SlotId: "weapon", Location: pb.ItemLocation_ITEM_LOCATION_BAG}
	a := &actor{c: &ch1State{node: 5, items: map[string]*pb.ItemInstanceView{"w": raw}}, s: &session{st: worldState{classID: "qmj"}}}
	if w := a.wearable(); w != nil {
		t.Fatalf("undecorated piece offered: %v", w.GetInstanceId())
	}
}

// A successful pickup asks for fresh views (the result's own view lacks
// the derived fields).
func TestPickupSuccessWantsViews(t *testing.T) {
	a := &actor{results: map[string][]*pb.AssetCommandResult{}}
	a.noteResult(&pb.AssetCommandResult{RequestId: "r", Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP, Result: pb.AssetResult_ASSET_RESULT_SUCCESS})
	if !a.wantViews {
		t.Fatal("no view refresh after a pickup")
	}
}
