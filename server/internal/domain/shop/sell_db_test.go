package shop_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Selling a base piece (24 §7.1, §8.2; 05_technology/02 §8): the instance
// moves to the buyback escrow, the wallet is credited with the liability
// accrued at generation (the expected value from econ.VendorPrice), the
// entry is BUYBACK_AVAILABLE until sale + 24 h, and the sale event says
// what liability was settled.
func TestSellBasePiece(t *testing.T) {
	t.Parallel()
	price := formalVendorPrice(t, "weapon", "ling", "lianqi")
	v := newEnv(t, 0)
	v.equip(t, basePiece(5001, 0, price))
	res := v.run(t, sell("s1", price, 5001))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.balance(t); got != price {
		t.Errorf("balance %d, want %d", got, price)
	}
	es := v.entries(t)
	if len(es) != 1 {
		t.Fatalf("entries %+v", es)
	}
	e := es[0]
	if e.item != 5001 || e.price != price || e.liability != price || e.state != "BUYBACK_AVAILABLE" ||
		!e.expires.Equal(t0.Add(24*3600e9)) {
		t.Errorf("entry %+v", e)
	}
	if loc, ref := v.itemAt(t, 5001); loc != "NPC_BUYBACK_ESCROW" || ref != e.id {
		t.Errorf("item at %s %d, want escrow %d", loc, ref, e.id)
	}
	// The proceeds settle the liability: a SHOP_SELL credit of the class
	// VENDOR_SALE carrying the piece's own source class (ISS-306①: read
	// apart as 出售变现, counted into the NATURAL account), one per piece.
	var biz, src, origin string
	var amount int64
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT business_type, source_class, coalesce(origin_source_class, ''),
		amount FROM wallet_entries WHERE entry_id = $1`, e.walletEntry).Scan(&biz, &src, &origin, &amount); err != nil {
		t.Fatal(err)
	}
	if biz != "SHOP_SELL" || src != "VENDOR_SALE" || origin != "NATURAL" || amount != price {
		t.Errorf("sale entry %s %s %s %d", biz, src, origin, amount)
	}
	evs := v.events.named(shop.EventSaleCompleted)
	if len(evs) != 1 {
		t.Fatalf("%d sale events", len(evs))
	}
	// ISS-306⑤: npc is the configured npc_id, the entity ID its own field.
	if f, _ := field(evs[0], "npc"); f.Str != testNPC {
		t.Errorf("npc %+v, want %s", f, testNPC)
	}
	if f, _ := field(evs[0], "npc_entity"); f.Int != 9 {
		t.Errorf("npc_entity %+v, want 9", f)
	}
	if f, _ := field(evs[0], "liability_settled"); f.Int != price {
		t.Errorf("liability_settled %+v, want %d", f, price)
	}
	if f, _ := field(evs[0], "buyback_expires_at"); f.Int != t0.Add(24*3600e9).UnixMilli() {
		t.Errorf("buyback_expires_at %+v", f)
	}
	if n := len(v.events.refused); n != 0 {
		t.Errorf("events refused by the registry: %v", v.events.refused)
	}
	if res.GetViews().GetBuyback().GetCount() != 1 || len(res.GetViews().GetRemovedItemIds()) != 1 {
		t.Errorf("views %v", res.GetViews())
	}
}

// TX-009: a sale whose answer was lost is retried with the same request:
// one entry, one credit; a retry after a failed commit sells once.
func TestSellRetryIsIdempotent(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	v.equip(t, basePiece(5001, 0, 2))
	v.failAt = true
	first := v.run(t, sell("s1", 2, 5001))
	if first.GetResult() == success {
		t.Fatalf("commit failure answered %s", first.GetResult())
	}
	if n := len(v.entries(t)); n != 0 || v.balance(t) != 0 {
		t.Fatalf("failed commit left %d entries, balance %d", n, v.balance(t))
	}
	v.failAt = false
	for range 3 {
		wantResult(t, v.run(t, sell("s1", 2, 5001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	}
	if n := len(v.entries(t)); n != 1 {
		t.Errorf("%d entries, want 1", n)
	}
	if got := v.balance(t); got != 2 {
		t.Errorf("balance %d, want 2", got)
	}
	if n := len(v.events.named(shop.EventSaleCompleted)); n != 1 {
		t.Errorf("%d sale events, want 1", n)
	}
}

// What the NPC does not take (24 §7.2; 15 §8; AGENTS.md §4): locked pieces,
// bought-bound goods (any stack), test-marked instances, sets; a stale
// total. Each refusal changes nothing.
func TestSellRefusals(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	v.equip(t, basePiece(5001, 0, 2))
	wantResult(t, v.run(t, sell("r0", 3, 5001)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED)
	wantResult(t, v.run(t, lock("l1", 5001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	gm := basePiece(5002, 1, 2)
	gm.source = "GM"
	v.equip(t, gm)
	set := basePiece(5003, 2, 2)
	set.setID = "set_qh"
	v.equip(t, set)
	v.put(t, 5004, "hp_t2", 3, 3)
	cases := []struct {
		name string
		cmd  *pb.AssetCommand
		code pb.ErrorCode
	}{
		{"locked", sell("r1", 2, 5001), pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED},
		{"test marked", sell("r2", 2, 5002), pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE},
		{"set piece", sell("r3", 2, 5003), pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE},
		{"bought-bound stack", sell("r4", 0, 5004), pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE},
		{"unknown item", sell("r6", 2, 5999), pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantResult(t, v.run(t, c.cmd), rejected, c.code) })
	}
	if n := len(v.entries(t)); n != 0 || v.balance(t) != 0 {
		t.Errorf("refusals left %d entries, balance %d", n, v.balance(t))
	}
	if n := len(v.events.named(shop.EventSaleCompleted)); n != 0 {
		t.Errorf("%d sale events", n)
	}
}

// Tutorial gear sells for 0 (no wallet entry) and can be bought back for 0.
func TestSellTutorialGearForNothing(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	p := basePiece(5001, 0, 2)
	p.entitlement, p.source = true, "QUEST"
	v.equip(t, p)
	if pv := v.preview(t, 5001); pv.GetTotal() != 0 || !pv.GetSellable() {
		t.Fatalf("preview %v", pv)
	}
	wantResult(t, v.run(t, sell("s1", 0, 5001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	es := v.entries(t)
	if len(es) != 1 || es[0].price != 0 || es[0].walletEntry != 0 || v.balance(t) != 0 {
		t.Fatalf("entries %+v balance %d", es, v.balance(t))
	}
	wantResult(t, v.run(t, buyback("b1", entryID(es[0]), 0)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if loc, _ := v.itemAt(t, 5001); loc != "BAG" {
		t.Errorf("bought back to %s", loc)
	}
}

// Batch sales (15 §8, 24 §7.1): 宝品以上, 极品资质 and locked pieces cannot
// be in a batch — the server refuses the whole batch; the same 宝品 sells
// alone.
func TestBatchSaleProtection(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	v.equip(t, basePiece(5001, 0, 1))
	bao := basePiece(5002, 1, 2)
	bao.quality = "bao"
	v.equip(t, bao)
	superb := basePiece(5003, 2, 1)
	superb.band = "superb"
	v.equip(t, superb)
	// The fixture cap is 2 (one sale holds at most that many, ISS-306⑥).
	pv := v.preview(t, 5001, 5002)
	if pv.GetSellable() || pv.GetLines()[0].GetBlockReason() != pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED ||
		pv.GetLines()[1].GetBlockReason() != pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED {
		t.Errorf("preview %v", pv)
	}
	if pv := v.preview(t, 5001, 5003); pv.GetSellable() ||
		pv.GetLines()[1].GetBlockReason() != pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED {
		t.Errorf("preview %v", pv)
	}
	// ISS-306②: a protected piece in a batch is SELL_PROTECTED.
	wantResult(t, v.run(t, sell("r1", 3, 5001, 5002)), rejected, pb.ErrorCode_ERROR_CODE_SELL_PROTECTED)
	wantResult(t, v.run(t, sell("r2", 2, 5001, 5003)), rejected, pb.ErrorCode_ERROR_CODE_SELL_PROTECTED)
	if n := len(v.entries(t)); n != 0 {
		t.Fatalf("refused batches left %d entries", n)
	}
	wantResult(t, v.run(t, sell("s1", 2, 5002)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, sell("s2", 2, 5001, 5003)), rejected, pb.ErrorCode_ERROR_CODE_SELL_PROTECTED)
	wantResult(t, v.run(t, sell("s3", 1, 5003)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
}

// DEC-2026-155 with 24 §8.2 “超出前必须提示”: the preview tells how many
// of the oldest entries a sale over the cap would evict, the sale reports
// how many it evicted; the evicted entries close EXPIRED_SALVAGED (EVICTED)
// and only then are their instances destroyed. The fixture cap is 2.
func TestSaleOverCapEvictsOldestWithNotice(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	for i := range 3 {
		v.equip(t, basePiece(int64(5001+i), i, 1))
	}
	wantResult(t, v.run(t, sell("s1", 1, 5001)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.clk.Advance(1e9)
	wantResult(t, v.run(t, sell("s2", 1, 5002)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	pv := v.preview(t, 5003)
	if pv.GetBuybackCount() != fixtureBuybackCap || pv.GetBuybackLimit() != fixtureBuybackCap || pv.GetEvictCount() != 1 {
		t.Fatalf("preview count %d limit %d evict %d", pv.GetBuybackCount(), pv.GetBuybackLimit(), pv.GetEvictCount())
	}
	if !v.view(t, "svc_bs_shop").GetBuyback().GetNearFull() {
		t.Error("buyback view not near full")
	}
	// ISS-306③: the player confirmed evicting one (the preview's
	// evict_count); TestSaleEvictionNeedsConfirmation covers the refusal.
	res := v.run(t, sellAck("s3", 1, 1, 5003))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if res.GetBuybackEvicted() != 1 {
		t.Errorf("buyback_evicted %d, want 1", res.GetBuybackEvicted())
	}
	es := v.entries(t)
	if len(es) != 3 || es[0].item != 5001 || es[0].state != "EXPIRED_SALVAGED" || es[0].reason != "EVICTED" ||
		es[1].state != "BUYBACK_AVAILABLE" || es[2].state != "BUYBACK_AVAILABLE" {
		t.Fatalf("entries %+v", es)
	}
	if loc, _ := v.itemAt(t, 5001); loc != "DESTROYED" {
		t.Errorf("evicted piece at %s", loc)
	}
	if v.balance(t) != 3 {
		t.Errorf("balance %d, want 3 (eviction keeps the proceeds)", v.balance(t))
	}
}
