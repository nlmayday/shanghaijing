package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// 出售预览（P2-B11 他方请求，ShopSellPreviewRequest 1004 → ShopSellPreview 1104）：循环内判 NPC、距离，
// 并确认该 NPC 在距离内有 BUYBACK 服务（出售与回购同一 NPC，24§4）；通过的请求交给循环外
// （Config.PreviewSale）读库，结果经 SellPreviewed 投回循环，以原 request_id 回 ShopSellPreview 或 ErrorReply。

func sellPreviewReq(req string, npcID entity.ID, items ...*pb.ItemAmount) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_ShopSellPreviewRequest{
		ShopSellPreviewRequest: &pb.ShopSellPreviewRequest{Items: items, NpcEntityId: uint64(npcID)}}}
}

// 近处（2 米，回购服务 5 米）：请求交给循环外（角色、request_id、NPC、物品），循环内不回包；投回的预览以原
// request_id 下发，evict_count 等字段原样带回，B 线的预览对象不被改动。
func TestSellPreviewNearHandsOutAndAnswers(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true)
	merchant := r.ids["npc_fx_merchant"]
	items := []*pb.ItemAmount{{ItemId: "i1", Amount: 1}, {ItemId: "i2"}}
	if a := answers(r.step(sellPreviewReq("sp", merchant, items...)), "sp"); len(a) != 0 {
		t.Fatalf("answered on the loop before the preview: %v", a)
	}
	if len(r.sales) != 1 {
		t.Fatalf("handed out %+v, want one request", r.sales)
	}
	q := r.sales[0]
	if q.Character != 9 || q.RequestID != "sp" || q.NPC != uint64(merchant) || len(q.Items) != 2 ||
		q.Items[0].GetItemId() != "i1" || q.Items[1].GetItemId() != "i2" {
		t.Fatalf("handed out %+v", q)
	}
	preview := &pb.ShopSellPreview{Total: 30, CurrencyId: "lingshi", Sellable: true, BuybackCount: 12,
		BuybackLimit: 12, EvictCount: 2, ConfigHash: "h",
		Lines: []*pb.ShopSellLine{{ItemId: "i1", Amount: 1, UnitPrice: 10, Subtotal: 10}, {ItemId: "i2", Amount: 1, UnitPrice: 20, Subtotal: 20}}}
	r.sc.SellPreviewed(r.tick(), q, preview, 0)
	a := answers(r.fr.take(), "sp")
	if len(a) != 1 || a[0].GetShopSellPreview() == nil {
		t.Fatalf("replies %v, want one ShopSellPreview", a)
	}
	p := a[0].GetShopSellPreview()
	if p.GetEvictCount() != 2 || p.GetBuybackCount() != 12 || p.GetBuybackLimit() != 12 || p.GetTotal() != 30 ||
		!p.GetSellable() || len(p.GetLines()) != 2 || p.GetConfigHash() != "h" || p.GetCurrencyId() != "lingshi" {
		t.Fatalf("preview %v", p)
	}
}

// 远处（6 米，回购服务 5 米）、NPC 不存在、npc_entity_id = 0、不是 NPC：1060，不交出。
func TestSellPreviewOutOfRange(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 20_000, Y: 25_000}, true)
	merchant := r.ids["npc_fx_merchant"]
	for name, id := range map[string]entity.ID{"far": merchant, "zero": 0, "missing": 404, "player": r.pl.ID} {
		wantError(t, r.step(sellPreviewReq(name, id, &pb.ItemAmount{ItemId: "i1"})), name,
			pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	}
	if len(r.sales) != 0 {
		t.Fatalf("handed out %+v", r.sales)
	}
}

// 站在没有 BUYBACK 服务的 NPC 旁（驿站只有传送）：1060，不交出。
func TestSellPreviewWrongService(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 39_000, Y: 25_000}, true)
	wantError(t, r.step(sellPreviewReq("c", r.ids["npc_fx_courier"], &pb.ItemAmount{ItemId: "i1"})), "c",
		pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	if len(r.sales) != 0 {
		t.Fatalf("handed out %+v", r.sales)
	}
}

// 循环外失败：投回的错误码以原 request_id 回 ErrorReply；空预览无错误也回 UNAVAILABLE；没接线回
// NOT_IMPLEMENTED；投回时玩家已不在本图什么都不发。
func TestSellPreviewFailuresAnswer(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true)
	r.step(sellPreviewReq("sp", r.ids["npc_fx_merchant"], &pb.ItemAmount{ItemId: "i1"}))
	if len(r.sales) != 1 {
		t.Fatalf("handed out %+v", r.sales)
	}
	r.sc.SellPreviewed(r.tick(), r.sales[0], nil, pb.ErrorCode_ERROR_CODE_INTERNAL)
	wantError(t, r.fr.take(), "sp", pb.ErrorCode_ERROR_CODE_INTERNAL)
	r.sc.SellPreviewed(r.tick(), r.sales[0], nil, 0)
	wantError(t, r.fr.take(), "sp", pb.ErrorCode_ERROR_CODE_UNAVAILABLE)

	gone := r.sales[0]
	gone.Character = 77
	r.sc.SellPreviewed(r.tick(), gone, &pb.ShopSellPreview{}, 0)
	if a := answers(r.fr.take(), "sp"); len(a) != 0 {
		t.Fatalf("answered a player not on the map: %v", a)
	}

	bare := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, false)
	wantError(t, bare.step(sellPreviewReq("np", bare.ids["npc_fx_merchant"])), "np",
		pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
}
