package shop_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B11b: the ISS-306 rulings (总指挥 2026-12-14) and ISS-305① on sales.

// ISS-306③: evicting buyback entries destroys the player's assets, so the
// server needs the player's confirmation. A sale that would evict more
// entries than ShopSell.acknowledged_evict_count is refused with
// BUYBACK_EVICT_UNCONFIRMED and the fresh preview, and changes nothing; the
// same sale with the preview's evict_count acknowledged goes through. The
// fixture cap is 2.
func TestSaleEvictionNeedsConfirmation(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	for i := range 4 {
		v.equip(t, basePiece(int64(5001+i), i, 1))
	}
	wantResult(t, v.run(t, sell("s1", 1, 5001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.clk.Advance(1e9)
	wantResult(t, v.run(t, sell("s2", 1, 5002)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	balance := v.balance(t)
	res := v.run(t, sell("u1", 2, 5003, 5004))
	wantResult(t, res, rejected, pb.ErrorCode_ERROR_CODE_BUYBACK_EVICT_UNCONFIRMED)
	pv := res.GetSellPreview()
	if pv.GetEvictCount() != 2 || pv.GetBuybackCount() != fixtureBuybackCap || pv.GetTotal() != 2 || !pv.GetSellable() ||
		len(pv.GetLines()) != 2 || pv.GetLines()[0].GetItemId() != "5003" || pv.GetBuybackLimit() != fixtureBuybackCap {
		t.Fatalf("refusal preview %v", pv)
	}
	// Under-acknowledged: still refused.
	wantResult(t, v.run(t, sellAck("u2", 2, 1, 5003, 5004)), rejected, pb.ErrorCode_ERROR_CODE_BUYBACK_EVICT_UNCONFIRMED)
	es := v.entries(t)
	if len(es) != 2 || es[0].state != "BUYBACK_AVAILABLE" || es[1].state != "BUYBACK_AVAILABLE" || v.balance(t) != balance {
		t.Fatalf("refusal changed entries %+v, balance %d", es, v.balance(t))
	}
	for _, id := range []int64{5001, 5002} {
		if loc, _ := v.itemAt(t, id); loc != "NPC_BUYBACK_ESCROW" {
			t.Errorf("%d at %s after a refused sale", id, loc)
		}
	}
	if n := len(v.events.named(shop.EventSaleCompleted)); n != 2 {
		t.Errorf("%d sale events, want 2", n)
	}
	res = v.run(t, sellAck("s3", 2, pv.GetEvictCount(), 5003, 5004))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if res.GetBuybackEvicted() != 2 || res.GetSellPreview() != nil {
		t.Errorf("evicted %d, preview %v", res.GetBuybackEvicted(), res.GetSellPreview())
	}
}

// ISS-306⑥: one sale holds at most the buyback cap (configured, 2 in the
// fixture); more is refused before anything is touched, and the preview
// refuses as many with ErrTooManyPieces.
func TestSaleOverBatchCapRefused(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	for i := range 3 {
		v.equip(t, basePiece(int64(5001+i), i, 1))
	}
	wantResult(t, v.run(t, sell("r1", 3, 5001, 5002, 5003)), pb.AssetResult_ASSET_RESULT_FAILED_FINAL,
		pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	if n := len(v.entries(t)); n != 0 || v.balance(t) != 0 {
		t.Fatalf("refused sale left %d entries, balance %d", n, v.balance(t))
	}
	items := make([]*pb.ItemAmount, 3)
	for i := range items {
		items[i] = &pb.ItemAmount{ItemId: strconv.Itoa(5001 + i), Amount: 1}
	}
	if _, err := v.viewer.SellPreview(context.Background(), char, acct, items); !errors.Is(err, shop.ErrTooManyPieces) {
		t.Errorf("preview of 3: got %v, want ErrTooManyPieces", err)
	}
	if pv := v.preview(t, 5001, 5002); !pv.GetSellable() || pv.GetTotal() != 2 {
		t.Errorf("preview of 2: %v", pv)
	}
}

// ISS-305①: the temporary starter weapon (source STARTER) cannot be sold:
// the preview marks it NOT_BUYABLE and the sale is SHOP_NOT_SELLABLE,
// alone or in a batch.
func TestStarterWeaponNotSellable(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	p := basePiece(5001, 0, 0)
	p.entitlement, p.source = true, "STARTER"
	v.equip(t, p)
	v.equip(t, basePiece(5002, 1, 1))
	if pv := v.preview(t, 5001); pv.GetSellable() ||
		pv.GetLines()[0].GetBlockReason() != pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE {
		t.Errorf("preview %v", pv)
	}
	wantResult(t, v.run(t, sell("r1", 0, 5001)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE)
	wantResult(t, v.run(t, sell("r2", 1, 5002, 5001)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE)
	if loc, _ := v.itemAt(t, 5001); loc != "BAG" || len(v.entries(t)) != 0 {
		t.Errorf("starter weapon at %s, %d entries", loc, len(v.entries(t)))
	}
}

// ISS-306①⑤ on the buyback: the debit reverses the sale in its class and
// origin, and the event names the configured NPC and the entity.
func TestBuybackReversesVendorSale(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	v.equip(t, basePiece(5001, 0, 4))
	wantResult(t, v.run(t, sell("s1", 4, 5001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	es := v.entries(t)
	wantResult(t, v.run(t, buyback("b1", entryID(es[0]), 4)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	var src, origin, dir string
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT source_class, coalesce(origin_source_class, ''), direction
		FROM wallet_entries WHERE reverses_entry_id = $1`, es[0].walletEntry).Scan(&src, &origin, &dir); err != nil {
		t.Fatal(err)
	}
	if src != "VENDOR_SALE" || origin != "NATURAL" || dir != "DEBIT" {
		t.Errorf("buyback entry %s %s %s", src, origin, dir)
	}
	evs := v.events.named(shop.EventBuybackCompleted)
	if len(evs) != 1 {
		t.Fatalf("%d buyback events", len(evs))
	}
	if f, _ := field(evs[0], "npc"); f.Str != testNPC {
		t.Errorf("npc %+v, want %s", f, testNPC)
	}
	if f, _ := field(evs[0], "npc_entity"); f.Int != 9 {
		t.Errorf("npc_entity %+v, want 9", f)
	}
	if n := len(v.events.refused); n != 0 {
		t.Errorf("events refused by the registry: %v", v.events.refused)
	}
}

// ISS-306⑦ with the shop view: stacks are not bought back (false, 0).
func TestOffersSayWhetherTheySellBack(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	for _, o := range v.view(t, "svc_bs_shop").GetOffers() {
		if o.GetSellBackAllowed() || o.GetSellBackPrice() != 0 {
			t.Errorf("offer %s sells back %v for %d", o.GetOfferId(), o.GetSellBackAllowed(), o.GetSellBackPrice())
		}
	}
}
