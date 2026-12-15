package shop_test

import (
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// expectUnchanged checks that a refused purchase left nothing: balance,
// bag items, counters, orders, ledgers and events.
func (v *env) expectUnchanged(t *testing.T, balance, items int64) {
	t.Helper()
	if got := v.balance(t); got != balance {
		t.Errorf("balance %d, want %d", got, balance)
	}
	if n := v.count(t, `SELECT count(*) FROM items WHERE container_id = $1`, bag); n != items {
		t.Errorf("bag items %d, want %d", n, items)
	}
	if n := v.count(t, `SELECT count(*) FROM shop_orders`); n != 0 {
		t.Errorf("orders %d, want 0", n)
	}
	if n := v.count(t, `SELECT coalesce(sum(purchased), 0) FROM shop_purchase_counters`); n != 0 {
		t.Errorf("counted %d, want 0", n)
	}
	if n := v.count(t, `SELECT count(*) FROM wallet_entries WHERE business_type = 'SHOP_BUY'`); n != 0 {
		t.Errorf("shop wallet entries %d, want 0", n)
	}
	if evs := v.events.named(shop.EventPurchaseCompleted); len(evs) != 0 {
		t.Errorf("%d purchase events, want 0", len(evs))
	}
}

// NS-01: 昆仑购买 1 份昆仑玉砂：扣 100 灵石（ceil(25×4)），获得角色绑定材料，日限购 +1；
// 账本记去向，订单带 5 分钟撤销截止，发 npc.store.purchase.completed（限购前后值）。
func TestBuyRegionMaterial(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	res := v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 1, 100))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.balance(t); got != 900 {
		t.Errorf("balance %d, want 900", got)
	}
	items := v.orderItems(t, "b1")
	if len(items) != 1 {
		t.Fatalf("order items %v", items)
	}
	var tpl, binding, class string
	var owner, amount int64
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT template_id, binding, bound_owner_id, amount, source_class
		FROM items WHERE item_id = $1 AND container_id = $2`, items[0], bag).Scan(&tpl, &binding, &owner, &amount, &class); err != nil {
		t.Fatal(err)
	}
	if tpl != "mat_hs" || binding != "CHARACTER" || owner != char || amount != 1 || class != "STORE" {
		t.Errorf("item %s %s %d %d %s", tpl, binding, owner, amount, class)
	}
	if got := v.purchased(t, "o_kl_ref"); got != 1 {
		t.Errorf("purchased %d, want 1", got)
	}
	if n := v.count(t, `SELECT count(*) FROM shop_purchase_counters WHERE offer_id = 'o_kl_ref' AND reset_at = $1`, nextDay); n != 1 {
		t.Errorf("counter rows resetting at the next 05:00: %d", n)
	}
	if n := v.count(t, `SELECT count(*) FROM wallet_entries WHERE business_type = 'SHOP_BUY' AND direction = 'DEBIT'
		AND amount = 100 AND source_class = 'SINK' AND sink_subclass = 'NPC_SHOP' AND request_id = 'b1'`); n != 1 {
		t.Errorf("shop debit entries %d, want 1", n)
	}
	if n := v.count(t, `SELECT count(*) FROM shop_orders WHERE request_id = 'b1' AND state = 'COMPLETED'
		AND undo_until = $1 AND total_price = 100 AND unit_price = 100 AND quantity = 1 AND NOT merged`, t0.Add(5*time.Minute)); n != 1 {
		t.Errorf("orders %d, want 1", n)
	}
	if g := res.GetGrants(); len(g) != 1 || g[0].GetRefId() != "mat_hs" || g[0].GetAmount() != 1 || !g[0].GetBound() ||
		g[0].GetIconAssetId() != iconMatHS {
		t.Errorf("grants %v", g)
	}
	evs := v.events.named(shop.EventPurchaseCompleted)
	if len(evs) != 1 {
		t.Fatalf("%d purchase events", len(evs))
	}
	want := map[string]any{"npc": "npc_kl", "shop_id": "svc_kl_shop", "offer": "o_kl_ref", "quantity": int64(1),
		"price": int64(100), "limit_before": int64(0), "limit_after": int64(1)}
	for k, w := range want {
		f, ok := field(evs[0], k)
		if !ok || (f.Str != w && f.Int != w) {
			t.Errorf("field %s = %+v (%v), want %v", k, f, ok, w)
		}
	}
	if len(v.events.refused) != 0 {
		t.Errorf("registry refusals %v", v.events.refused)
	}
	if len(res.GetViews().GetWallets()) == 0 || len(res.GetViews().GetStacks()) == 0 {
		t.Errorf("views %v", res.GetViews())
	}
}

// NS-02 前半句：二阶归血散在黑水与昆仑同价 15（药品读自身 r_item）。
func TestPotionSamePriceInTwoRegions(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	for _, c := range []struct{ shop, offer string }{{"svc_bs_shop", "o_bs_hp2"}, {"svc_kl_shop", "o_kl_hp2"}} {
		o := offerIn(v.view(t, c.shop), c.offer)
		if o == nil || o.GetUnitPrice() != 15 || o.GetCurrencyId() != stone {
			t.Fatalf("%s view %v", c.offer, o)
		}
	}
	wantResult(t, v.run(t, buy("b1", "svc_bs_shop", "o_bs_hp2", 1, 2, 30)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, buy("b2", "svc_kl_shop", "o_kl_hp2", 1, 1, 15)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.balance(t); got != 955 {
		t.Errorf("balance %d, want 955", got)
	}
}

// NS-07: 同请求并发购买两次：只交付一次、只扣一次、限购只计一次。
func TestConcurrentSameRequestDeliversOnce(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	var wg sync.WaitGroup
	results := make([]*pb.AssetCommandResult, 6)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = v.run(t, buy("same", "svc_kl_shop", "o_kl_ref", 1, 1, 100))
		}(i)
	}
	wg.Wait()
	for i, r := range results {
		if r.GetResult() != success {
			t.Errorf("reply %d: %s %s", i, r.GetResult(), r.GetErrorCode())
		}
	}
	if got := v.balance(t); got != 900 {
		t.Errorf("balance %d, want 900", got)
	}
	if got := v.purchased(t, "o_kl_ref"); got != 1 {
		t.Errorf("purchased %d, want 1", got)
	}
	if n := v.count(t, `SELECT count(*) FROM items WHERE container_id = $1`, bag); n != 1 {
		t.Errorf("bag items %d, want 1", n)
	}
	if n := v.count(t, `SELECT count(*) FROM shop_orders`); n != 1 {
		t.Errorf("orders %d, want 1", n)
	}
	if evs := v.events.named(shop.EventPurchaseCompleted); len(evs) != 1 {
		t.Errorf("%d purchase events, want 1", len(evs))
	}
}

// NS-12: 商品热更新后提交旧版本或旧价：拒绝，不按旧值扣款；视图给出新价与新版本。
func TestStaleOfferOrPriceIsRefused(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	src := fixtureSource()
	for _, o := range src.tables["npc/offers"] {
		if o["offer_id"] == "o_kl_ref" {
			o["offer_version"], o["base_price"] = int64(2), int64(30)
		}
	}
	v.setCatalog(t, src)
	wantResult(t, v.run(t, buy("old", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_OFFER_CHANGED)
	wantResult(t, v.run(t, buy("oldprice", "svc_kl_shop", "o_kl_ref", 2, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED)
	v.expectUnchanged(t, 1000, 0)
	o := offerIn(v.view(t, "svc_kl_shop"), "o_kl_ref")
	if o == nil || o.GetOfferVersion() != 2 || o.GetUnitPrice() != 120 {
		t.Fatalf("view after the update %v", o)
	}
	wantResult(t, v.run(t, buy("new", "svc_kl_shop", "o_kl_ref", 2, 1, 120)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.balance(t); got != 880 {
		t.Errorf("balance %d, want 880", got)
	}
}

// 余额不足、背包没有合法位置、超过限购、超过库存、商品不属于该商店、数量非法：各自被拒且什么都不变。
func TestRefusalsChangeNothing(t *testing.T) {
	t.Parallel()
	t.Run("balance", func(t *testing.T) {
		t.Parallel()
		v := newEnv(t, 99)
		wantResult(t, v.run(t, buy("b", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT)
		v.expectUnchanged(t, 99, 0)
	})
	t.Run("bag full", func(t *testing.T) {
		t.Parallel()
		v := newEnv(t, 1000)
		for s := 0; s < bagSlots; s++ {
			v.put(t, int64(9000+s), "mat_hs", 1, s)
		}
		wantResult(t, v.run(t, buy("b", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_BAG_FULL)
		v.expectUnchanged(t, 1000, int64(bagSlots))
	})
	t.Run("limit", func(t *testing.T) {
		t.Parallel()
		v := newEnv(t, 1000)
		wantResult(t, v.run(t, buy("b", "svc_kl_shop", "o_kl_ref", 1, 6, 600)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED)
		v.expectUnchanged(t, 1000, 0)
	})
	t.Run("stock", func(t *testing.T) {
		t.Parallel()
		v := newEnv(t, 1000)
		wantResult(t, v.run(t, buy("b", "svc_kl_shop", "o_kl_stock", 1, 4, 400)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_STOCK_EXHAUSTED)
		v.expectUnchanged(t, 1000, 0)
	})
	t.Run("other shop", func(t *testing.T) {
		t.Parallel()
		v := newEnv(t, 1000)
		wantResult(t, v.run(t, buy("b", "svc_bs_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_OFFER_NOT_FOUND)
		v.expectUnchanged(t, 1000, 0)
	})
	t.Run("quantity", func(t *testing.T) {
		t.Parallel()
		v := newEnv(t, 1000)
		wantResult(t, v.run(t, buy("b", "svc_kl_shop", "o_kl_ref", 1, 0, 0)), pb.AssetResult_ASSET_RESULT_FAILED_FINAL,
			pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
		v.expectUnchanged(t, 1000, 0)
	})
}

// 库存是全服按商品计（未设重置周期时不重置）：买完 3 件后再买被拒，视图卡在库存。
func TestStockRunsOut(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_stock", 1, 3, 300)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, buy("b2", "svc_kl_shop", "o_kl_stock", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_STOCK_EXHAUSTED)
	o := offerIn(v.view(t, "svc_kl_shop"), "o_kl_stock")
	if o == nil || o.Stock == nil || o.GetStock() != 0 || o.GetMaxQuantity() != 0 ||
		o.GetMaxQuantityReason() != pb.QuantityCapReason_QUANTITY_CAP_REASON_STOCK || o.GetAvailable() ||
		o.GetUnavailableErrorCode() != pb.ErrorCode_ERROR_CODE_SHOP_STOCK_EXHAUSTED {
		t.Errorf("view %v", o)
	}
	var binding string
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT binding FROM items WHERE item_id = $1`, v.orderItems(t, "b1")[0]).Scan(&binding); err != nil || binding != "UNBOUND" {
		t.Errorf("unbound offer delivered %q %v", binding, err)
	}
}

// 限购按角色与业务日计：05:00 重置，跨重置点只重置一次；改名、删除后恢复都不重置。
func TestLimitByBusinessDay(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 5000)
	wantResult(t, v.run(t, buy("d1", "svc_kl_shop", "o_kl_ref", 1, 5, 500)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, buy("d1x", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED)
	// 改名、删除后恢复：限购记在角色 ID 上，不随这些变化。
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE characters SET display_name = '改名' WHERE character_id = $1`, char); err != nil {
		t.Fatal(err)
	}
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE characters SET lifecycle = 'PENDING_DELETE', delete_requested_at = $2,
		purge_at = $3 WHERE character_id = $1`, char, t0, t0.Add(72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE characters SET lifecycle = 'ACTIVE', delete_requested_at = NULL,
		purge_at = NULL WHERE character_id = $1`, char); err != nil {
		t.Fatal(err)
	}
	wantResult(t, v.run(t, buy("d1y", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED)
	o := offerIn(v.view(t, "svc_kl_shop"), "o_kl_ref")
	if o == nil || o.GetPurchased() != 5 || o.GetPurchaseLimit() != 5 || o.GetResetAtUnixMs() != nextDay.UnixMilli() ||
		o.GetLimitPeriod() != pb.LimitPeriod_LIMIT_PERIOD_DAILY || o.GetLimitScope() != pb.LimitScope_LIMIT_SCOPE_CHARACTER ||
		o.GetMaxQuantityReason() != pb.QuantityCapReason_QUANTITY_CAP_REASON_LIMIT_REMAINING || o.GetAvailable() ||
		o.GetUnavailableErrorCode() != pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED {
		t.Errorf("view at the limit %v", o)
	}
	v.clk.Set(nextDay.Add(-time.Second))
	wantResult(t, v.run(t, buy("d1z", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED)
	v.clk.Set(nextDay)
	wantResult(t, v.run(t, buy("d2", "svc_kl_shop", "o_kl_ref", 1, 3, 300)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.clk.Set(nextDay.Add(time.Hour))
	wantResult(t, v.run(t, buy("d2b", "svc_kl_shop", "o_kl_ref", 1, 2, 200)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, buy("d2c", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED)
	if n := v.count(t, `SELECT count(*) FROM shop_purchase_counters WHERE offer_id = 'o_kl_ref'`); n != 2 {
		t.Errorf("counter periods %d, want 2", n)
	}
	if got := v.balance(t); got != 4000 {
		t.Errorf("balance %d, want 4000", got)
	}
}

// 限购计数与到账同一事务：提交失败时计数、余额、实例、订单都不变。
func TestCommitFailureKeepsEverything(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	v.failAt = true
	res := v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 1, 100))
	if res.GetResult() == success {
		t.Fatalf("result %s with a failing commit", res.GetResult())
	}
	v.expectUnchanged(t, 1000, 0)
	v.failAt = false
	wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.purchased(t, "o_kl_ref"); got != 1 {
		t.Errorf("purchased %d after the retry", got)
	}
}

// 第二次购买同一商品叠进第一次的堆叠（ISS-278：经 MergeIn，发 merged_in）；视图提示会并入。
func TestRepeatPurchaseMergesIn(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_hp2", 1, 2, 30)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if o := offerIn(v.view(t, "svc_kl_shop"), "o_kl_hp2"); o == nil || !o.GetMergesIntoStack() ||
		o.GetDestination() != pb.PurchaseDestination_PURCHASE_DESTINATION_BAG {
		t.Errorf("view %v", o)
	}
	wantResult(t, v.run(t, buy("b2", "svc_kl_shop", "o_kl_hp2", 1, 3, 45)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.count(t, `SELECT count(*) FROM items WHERE container_id = $1 AND amount = 5`, bag); n != 1 {
		t.Errorf("merged stacks of 5: %d", n)
	}
	if n := v.count(t, `SELECT count(*) FROM shop_orders WHERE request_id = 'b2' AND merged`); n != 1 {
		t.Errorf("merged orders %d", n)
	}
	if evs := v.events.named("asset.instance.merged_in"); len(evs) != 1 {
		t.Errorf("%d merged_in events", len(evs))
	} else if f, _ := field(evs[0], "source_type"); f.Str != "STORE" {
		t.Errorf("merged_in source_type %+v", f)
	}
}

// 山海城药铺只卖到角色已激活界碑的最高区域对应阶（24§4；价格仍按药品自身 r_item）。
func TestCityPharmacyTiers(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	avail := func() []bool {
		sv := v.view(t, "svc_city_shop")
		out := make([]bool, 5)
		for i := range out {
			o := offerIn(sv, "o_city_hp"+string(rune('1'+i)))
			out[i] = o != nil && o.GetAvailable()
		}
		return out
	}
	if a := avail(); !a[0] || a[1] {
		t.Errorf("no waystone: %v, want only tier 1", a)
	}
	wantResult(t, v.run(t, buy("c3", "svc_city_shop", "o_city_hp3", 1, 1, 20)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_OFFER_NOT_FOUND)
	v.activate(t, "lm_heishui", "w02")
	if a := avail(); !a[1] || a[2] {
		t.Errorf("黑水 waystone: %v, want tiers 1–2", a)
	}
	wantResult(t, v.run(t, buy("c2", "svc_city_shop", "o_city_hp2", 1, 1, 15)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.activate(t, "lm_kunlun", "w05")
	if a := avail(); !a[4] {
		t.Errorf("昆仑 waystone: %v, want tier 5", a)
	}
	if o := offerIn(v.view(t, "svc_city_shop"), "o_city_hp5"); o.GetUnitPrice() != 40 {
		t.Errorf("tier 5 price %d, want 40", o.GetUnitPrice())
	}
}
