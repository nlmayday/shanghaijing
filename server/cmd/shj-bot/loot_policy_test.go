package main

import (
	"slices"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Unit tests of the "hunt and loot" script's pure decisions (P2-D11):
// what goes to the NPC, what into the warehouse, when the bag is full and
// when the bot counts as stuck.

func bagItem(id, quality string) *pb.ItemInstanceView {
	return &pb.ItemInstanceView{InstanceId: id, QualityId: quality, SlotId: "weapon", ItemClass: pb.ItemClass_ITEM_CLASS_EQUIPMENT,
		Location: pb.ItemLocation_ITEM_LOCATION_BAG, SourceClass: pb.SourceClass_SOURCE_CLASS_NATURAL, Version: 1}
}

func TestPlanCampSplitsSalesAndDeposits(t *testing.T) {
	test := bagItem("test", "fan")
	test.TestMarked = true
	locked := bagItem("locked", "fan")
	locked.Locked = true
	starter := bagItem("starter", "fan")
	starter.SourceClass = pb.SourceClass_SOURCE_CLASS_STARTER
	worn := bagItem("worn", "fan")
	worn.Location = pb.ItemLocation_ITEM_LOCATION_EQUIPPED
	pend := bagItem("pend", "fan")
	pend.PendingRequestId = "r"
	blocked := bagItem("blocked", "ling")
	blocked.StoreBlocks = []*pb.StoreBlock{{Target: pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE}}
	items := map[string]*pb.ItemInstanceView{"a": bagItem("a", "fan"), "b": bagItem("b", "ling"), "test": test,
		"locked": locked, "starter": starter, "worn": worn, "pend": pend, "blocked": blocked}
	mat := &pb.StackView{StackId: "m", Amount: 4, Version: 2, Category: pb.StackCategory_STACK_CATEGORY_MATERIAL, Location: pb.ItemLocation_ITEM_LOCATION_BAG}
	pot := &pb.StackView{StackId: "p", Amount: 4, Category: pb.StackCategory_STACK_CATEGORY_CONSUMABLE, Location: pb.ItemLocation_ITEM_LOCATION_BAG}
	plan := planCamp(items, map[string]*pb.StackView{"m": mat, "p": pot}, "fan")
	if got := refIDs(plan.sell); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("sell %v, want only the natural, unlocked 凡品 a", got)
	}
	// test-marked, locked and starter pieces cannot be sold but can be stored
	if got := refIDs(plan.deposit); !slices.Equal(got, []string{"b", "locked", "m", "starter", "test"}) {
		t.Fatalf("deposit %v", got)
	}
	if plan.sell[0].version != 1 || plan.deposit[2].amount != 4 || plan.deposit[2].version != 2 {
		t.Fatalf("refs %+v %+v", plan.sell, plan.deposit)
	}
}

func refIDs(rs []itemRef) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.id)
	}
	return out
}

func TestBagFull(t *testing.T) {
	for _, c := range []struct {
		capacity, used uint32
		want           bool
	}{{0, 0, false}, {30, 10, false}, {30, 29, true}, {30, 30, true}, {30, 28, false}} {
		if got := bagFull(c.capacity, c.used); got != c.want {
			t.Errorf("bagFull(%d,%d)=%v", c.capacity, c.used, got)
		}
	}
}

func TestStallWatch(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := newStallWatch(30 * time.Second)
	if w.observe(t0, 1) {
		t.Fatal("first observation stalled")
	}
	if w.observe(t0.Add(29*time.Second), 1) {
		t.Fatal("stalled before the window")
	}
	if !w.observe(t0.Add(30*time.Second), 1) || w.count != 1 {
		t.Fatal("no stall after the window")
	}
	// a stall is counted once per window, then the watch starts over
	if w.observe(t0.Add(31*time.Second), 1) {
		t.Fatal("counted twice")
	}
	if !w.observe(t0.Add(61*time.Second), 1) || w.count != 2 {
		t.Fatal("second window not counted")
	}
	if w.observe(t0.Add(62*time.Second), 2) || w.observe(t0.Add(91*time.Second), 2) {
		t.Fatal("a change restarts the window")
	}
}

func TestProgressSignature(t *testing.T) {
	a := progressSignature(1000, 2000, 7, 3, 50, 1)
	if a != progressSignature(1100, 2100, 7, 3, 50, 1) {
		t.Fatal("moving inside one cell changed the signature")
	}
	for _, b := range []uint64{progressSignature(9000, 2000, 7, 3, 50, 1), progressSignature(1000, 2000, 8, 3, 50, 1),
		progressSignature(1000, 2000, 7, 4, 50, 1), progressSignature(1000, 2000, 7, 3, 51, 1), progressSignature(1000, 2000, 7, 3, 50, 2)} {
		if a == b {
			t.Fatal("a change of position, target, bag, wallet or step left the signature")
		}
	}
}

func TestPickableDrop(t *testing.T) {
	now := int64(10_000)
	own := &pb.GroundDrop{DropId: "own", OwnedByYou: true, ProtectedUntilUnixMs: now + 5000, ExpiresAtUnixMs: now + 60000}
	free := &pb.GroundDrop{DropId: "free", ProtectedUntilUnixMs: now - 1, ExpiresAtUnixMs: now + 60000}
	theirs := &pb.GroundDrop{DropId: "theirs", ProtectedUntilUnixMs: now + 1000, ExpiresAtUnixMs: now + 60000}
	gone := &pb.GroundDrop{DropId: "gone", OwnedByYou: true, ExpiresAtUnixMs: now - 1}
	for _, c := range []struct {
		d    *pb.GroundDrop
		want bool
	}{{own, true}, {free, true}, {theirs, false}, {gone, false}} {
		if got := pickable(c.d, now); got != c.want {
			t.Errorf("%s: %v", c.d.GetDropId(), got)
		}
	}
}

// ISS-399 standard player: kills held to the configured rate.
func TestKillPace(t *testing.T) {
	per := time.Hour / 150
	for _, c := range []struct {
		kills   int
		elapsed time.Duration
		perHour int64
		want    bool
	}{
		{0, 0, 150, true}, {1, 0, 150, false}, {1, per, 150, true}, {2, per, 150, false},
		{150, time.Hour, 150, true}, {151, time.Hour, 150, false}, {999, 0, 0, true},
	} {
		if got := paceAllows(c.kills, c.elapsed, c.perHour); got != c.want {
			t.Errorf("paceAllows(%d,%v,%d)=%v", c.kills, c.elapsed, c.perHour, got)
		}
	}
}

// Once the NPC refuses sales, what would have been sold goes to the
// warehouse instead.
func TestWithoutSales(t *testing.T) {
	p := campPlan{sell: []itemRef{{id: "s1"}}, deposit: []itemRef{{id: "d1"}}}
	got := p.withoutSales()
	if len(got.sell) != 0 || len(got.deposit) != 2 || got.deposit[0].id != "d1" || got.deposit[1].id != "s1" {
		t.Fatalf("plan %+v", got)
	}
	if len(p.sell) != 1 || len(p.deposit) != 1 {
		t.Fatalf("original plan changed: %+v", p)
	}
}

// A refused sale (ISS-407: items of test accounts are test-marked and the
// NPC does not buy them) is recorded by its error code and turns the bot
// to deposit only; it is not a camp refusal (which ends the visit).
func TestSaleRefusalTurnsToDepositOnly(t *testing.T) {
	st := newStats()
	a := &actor{results: map[string][]*pb.AssetCommandResult{}, s: &session{stats: st}}
	b := newLootBot(a, time.Minute)
	b.campLastRid, b.campLastSale = "r", true
	a.results["r"] = []*pb.AssetCommandResult{{RequestId: "r", Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE}}
	b.noteCampResult()
	if !b.noSale || b.campRefusals != 0 || st.counters["camp.sale_refused.SHOP_NOT_SELLABLE"] != 1 {
		t.Fatalf("noSale %v refusals %d counters %v", b.noSale, b.campRefusals, st.counters)
	}
}

// An unsellable preview names the first line's block reason.
func TestPreviewCode(t *testing.T) {
	p := &pb.ShopSellPreview{Lines: []*pb.ShopSellLine{{ItemId: "a"}, {ItemId: "b", BlockReason: pb.SellBlockReason_SELL_BLOCK_REASON_TEST_MARKED}}}
	if got := previewCode(p); got != "TEST_MARKED" {
		t.Fatalf("code %q", got)
	}
	if got := previewCode(&pb.ShopSellPreview{}); got != "UNSPECIFIED" {
		t.Fatalf("empty preview %q", got)
	}
}

// Monsters of tutorial-only spawn groups drop nothing: the loot script
// hunts the others.
func TestNearestMonsterSkipsLootless(t *testing.T) {
	s := &worldState{entities: map[uint64]*entityView{
		1: {kind: pb.EntityKind_ENTITY_KIND_MONSTER, pos: geom.Pt{X: 1000}, alive: true, template: "m101_tut"},
		2: {kind: pb.EntityKind_ENTITY_KIND_MONSTER, pos: geom.Pt{X: 5000}, alive: true, template: "m101"},
	}}
	if id, ok := s.nearestMonsterExcept(map[string]bool{"m101_tut": true}); !ok || id != 2 {
		t.Fatalf("got %d %v", id, ok)
	}
	if id, _ := s.nearestMonsterExcept(nil); id != 1 {
		t.Fatalf("no filter got %d", id)
	}
}
