package shop_test

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// sold sells piece 5001 (price 2) and returns its entry.
func sold(t *testing.T, v *env) entry {
	t.Helper()
	v.equip(t, basePiece(5001, 0, 2))
	wantResult(t, v.run(t, sell("s1", 2, 5001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	return v.entries(t)[0]
}

// NS-08: within 24 hours the buyback takes the original proceeds and
// returns the same instance — ID, source, binding, affixes and history —
// the debit reversing the sale credit; the entry ends BOUGHT_BACK.
func TestBuybackRestoresTheSameInstance(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	e := sold(t, v)
	before := v.itemEvents(t, 5001)
	v.clk.Advance(23 * time.Hour)
	res := v.run(t, buyback("b1", entryID(e), 2))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if loc, _ := v.itemAt(t, 5001); loc != "BAG" {
		t.Fatalf("bought back to %s", loc)
	}
	var src, binding, affixes, tpl string
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT i.source_class, i.binding, e.affixes::text, i.template_id FROM items i
		JOIN equipment_instances e USING (item_id) WHERE item_id = 5001`).Scan(&src, &binding, &affixes, &tpl); err != nil {
		t.Fatal(err)
	}
	if src != "NATURAL" || binding != "UNBOUND" || tpl != "eq_weapon_lq" || affixes == "[]" {
		t.Errorf("restored %s %s %s %s", src, binding, tpl, affixes)
	}
	if after := v.itemEvents(t, 5001); after != before+1 {
		t.Errorf("history %d rows, want %d kept plus the move back", after, before+1)
	}
	if v.balance(t) != 0 {
		t.Errorf("balance %d, want 0", v.balance(t))
	}
	if n := v.count(t, `SELECT count(*) FROM wallet_entries WHERE reverses_entry_id = $1`, e.walletEntry); n != 1 {
		t.Errorf("%d reversals of the sale credit", n)
	}
	if got := v.entries(t)[0]; got.state != "BOUGHT_BACK" || got.reason != "BOUGHT_BACK" {
		t.Errorf("entry %+v", got)
	}
	evs := v.events.named(shop.EventBuybackCompleted)
	if len(evs) != 1 {
		t.Fatalf("%d buyback events", len(evs))
	}
	if f, _ := field(evs[0], "original_sale_id"); f.Int != e.id {
		t.Errorf("original_sale_id %+v", f)
	}
	if len(res.GetGrants()) != 1 || res.GetGrants()[0].GetRefId() != "eq_weapon_lq" ||
		res.GetGrants()[0].GetIconAssetId() != iconWeapon || res.GetGrants()[0].GetNameKey() != "loc.item.eq_weapon_lq.name" {
		t.Errorf("grants %v", res.GetGrants())
	}
	if len(v.events.refused) != 0 {
		t.Errorf("events refused: %v", v.events.refused)
	}
}

// NS-09: a full bag or a short wallet refuses the buyback without a
// charge; the entry stays available and buyable once there is room.
func TestBuybackRefusedKeepsTheEntry(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	e := sold(t, v)
	for i := range bagSlots {
		v.put(t, int64(6001+i), "mat_hs", 1, i)
	}
	wantResult(t, v.run(t, buyback("b1", entryID(e), 2)), rejected, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if v.balance(t) != 2 || v.entries(t)[0].state != "BUYBACK_AVAILABLE" {
		t.Fatalf("bag full: balance %d entry %+v", v.balance(t), v.entries(t)[0])
	}
	bv := v.view(t, "svc_bs_shop").GetBuyback()
	if len(bv.GetEntries()) != 1 || bv.GetEntries()[0].GetBuyable() ||
		bv.GetEntries()[0].GetBlockErrorCode() != pb.ErrorCode_ERROR_CODE_BAG_FULL {
		t.Errorf("view %v", bv)
	}
	wantResult(t, v.run(t, discard("d1", 6001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.drain(t, 1)
	wantResult(t, v.run(t, buyback("b2", entryID(e), 2)), rejected, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT)
	if v.balance(t) != 1 || v.entries(t)[0].state != "BUYBACK_AVAILABLE" {
		t.Fatalf("short: balance %d entry %+v", v.balance(t), v.entries(t)[0])
	}
	wantResult(t, v.run(t, buyback("b3", entryID(e), 1)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED)
	v.fund(t, 1)
	wantResult(t, v.run(t, buyback("b4", entryID(e), 2)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
}

// TX-009: a buyback retried after a lost answer, or sent twice at once,
// charges once and returns the one instance.
func TestBuybackRetryChargesOnce(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	e := sold(t, v)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { v.run(t, buyback("b1", entryID(e), 2)) })
	}
	wg.Wait()
	wantResult(t, v.run(t, buyback("b1", entryID(e), 2)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if v.balance(t) != 0 {
		t.Errorf("balance %d, want 0", v.balance(t))
	}
	wantResult(t, v.run(t, buyback("b2", entryID(e), 2)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_BUYBACK_EXPIRED)
	if n := len(v.events.named(shop.EventBuybackCompleted)); n != 1 {
		t.Errorf("%d buyback events", n)
	}
	if n := v.count(t, `SELECT count(*) FROM items WHERE item_id = 5001 AND location = 'BAG'`); n != 1 {
		t.Errorf("instance not back once")
	}
}

// 24 §8.2, 05_technology/02 §8: past expires_at (absolute, from the sale
// commit) the buyback is refused; the expiry sweep closes the entry
// EXPIRED_SALVAGED and only then destroys the instance; a sweep before the
// expiry and a second sweep change nothing.
func TestBuybackExpiry(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	e := sold(t, v)
	x := v.expirer(t)
	v.clk.Advance(24*time.Hour - time.Millisecond)
	if n, err := x.Sweep(context.Background()); err != nil || n != 0 {
		t.Fatalf("early sweep %d %v", n, err)
	}
	if loc, _ := v.itemAt(t, 5001); loc != "NPC_BUYBACK_ESCROW" {
		t.Fatalf("swept early: %s", loc)
	}
	v.clk.Advance(time.Millisecond)
	wantResult(t, v.run(t, buyback("b1", entryID(e), 2)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_BUYBACK_EXPIRED)
	if n, err := x.Sweep(context.Background()); err != nil || n != 1 {
		t.Fatalf("sweep %d %v", n, err)
	}
	if n, err := x.Sweep(context.Background()); err != nil || n != 0 {
		t.Fatalf("second sweep %d %v", n, err)
	}
	if got := v.entries(t)[0]; got.state != "EXPIRED_SALVAGED" || got.reason != "EXPIRED" {
		t.Errorf("entry %+v", got)
	}
	if loc, _ := v.itemAt(t, 5001); loc != "DESTROYED" {
		t.Errorf("expired piece at %s", loc)
	}
	if v.balance(t) != 2 {
		t.Errorf("balance %d, want the proceeds kept", v.balance(t))
	}
	if bv := v.view(t, "svc_bs_shop").GetBuyback(); bv.GetCount() != 0 || len(bv.GetEntries()) != 0 {
		t.Errorf("view after expiry %v", bv)
	}
}

// The shop view lists the buyback entries with their instances (ShopView
// buyback, buyback_items), oldest first, with price and absolute expiry.
func TestShopViewListsBuyback(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 5)
	e := sold(t, v)
	sv := v.view(t, "svc_bs_shop")
	bv := sv.GetBuyback()
	if bv.GetCount() != 1 || bv.GetLimit() != fixtureBuybackCap || len(bv.GetEntries()) != 1 {
		t.Fatalf("buyback %v", bv)
	}
	got := bv.GetEntries()[0]
	if got.GetBuybackEntryId() != entryID(e) || got.GetItemId() != "5001" || got.GetPrice() != 2 ||
		got.GetCurrencyId() != stone || got.GetExpiresAtUnixMs() != e.expires.UnixMilli() || !got.GetBuyable() {
		t.Errorf("entry %v", got)
	}
	if len(sv.GetBuybackItems()) != 1 || sv.GetBuybackItems()[0].GetInstanceId() != "5001" ||
		sv.GetBuybackItems()[0].GetLocation() != pb.ItemLocation_ITEM_LOCATION_NPC_BUYBACK_ESCROW {
		t.Errorf("items %v", sv.GetBuybackItems())
	}
}

func discard(req string, id int64) *pb.AssetCommand {
	s := strconv.FormatInt(id, 10)
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_DISCARD, TargetIds: []string{s},
		Body: &pb.AssetCommand_ItemDiscard{ItemDiscard: &pb.ItemDiscard{ItemId: s}}}
}
