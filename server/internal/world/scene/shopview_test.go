package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 商店视图（P2-B10 他方请求②，ShopViewRequest 1003 → ShopView 1103）：循环内判 NPC、距离，并确认
// shop_id 是该 NPC 的 SHOP 服务；通过的请求交给循环外（Config.ViewShop）读库，结果经 ShopViewed 投回循环，
// 以原 request_id 回 ShopView（带 npc_entity_id）或 ErrorReply。任何失败都回错误码，不静默。

type shopRig struct {
	t   *testing.T
	sc  *scene.Scene
	fr  *frames
	pl  *entity.Entity
	n   uint64
	got []scene.ShopViewRequest
	// sales are the sell preview requests handed out (P2-B11 他方请求).
	sales []scene.SellPreviewRequest
	ids   map[string]entity.ID
}

func newShopRig(t *testing.T, at geom.Pt, wired bool) *shopRig {
	t.Helper()
	return newShopRigWith(t, at, wired, fixtureStands())
}

func newShopRigWith(t *testing.T, at geom.Pt, wired bool, stands []npc.Stand) *shopRig {
	t.Helper()
	r := &shopRig{t: t, fr: &frames{}, ids: map[string]entity.ID{}}
	cfg := scene.Config{MapID: "w01", Downlink: r.fr, NPCs: stands,
		Session: &session.Rules{PVE: 5000, PVP: 10_000},
		AOI:     aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}},
		Sync:    wsync.Config{MapID: "w01", TickHz: 20}}
	if wired {
		cfg.ViewShop = func(q scene.ShopViewRequest) { r.got = append(r.got, q) }
		cfg.PreviewSale = func(q scene.SellPreviewRequest) { r.sales = append(r.sales, q) }
	}
	r.sc = newScene(t, flat{}, cfg)
	for _, e := range r.sc.Entities().All() {
		if e.Kind == entity.NPC {
			r.ids[e.Profile.NPCID] = e.ID
		}
	}
	var err error
	r.pl, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(at, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	r.step()
	return r
}

func (r *shopRig) step(envs ...*pb.Envelope) []*pb.Envelope {
	r.n++
	tk := zone.Tick{Seq: r.n, At: num.Millis(50 * r.n)}
	for _, env := range envs {
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: env})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
	return r.fr.take()
}

func (r *shopRig) tick() zone.Tick { return zone.Tick{Seq: r.n, At: num.Millis(50 * r.n)} }

func shopViewReq(req, shopID string, npcID entity.ID) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_ShopViewRequest{ShopViewRequest: &pb.ShopViewRequest{
		ShopId: shopID, NpcEntityId: uint64(npcID)}}}
}

// answers are the replies carrying request ID req.
func answers(got []*pb.Envelope, req string) []*pb.Envelope {
	var out []*pb.Envelope
	for _, env := range got {
		if env.GetRequestId() == req {
			out = append(out, env)
		}
	}
	return out
}

func wantError(t *testing.T, got []*pb.Envelope, req string, want pb.ErrorCode) {
	t.Helper()
	a := answers(got, req)
	if len(a) != 1 || a[0].GetError().GetCode() != want {
		t.Fatalf("%s: replies %v, want one ErrorReply %v", req, a, want)
	}
}

// 近处打开本 NPC 的商店：请求交给循环外（角色、request_id、NPC、shop_id），循环内不回包；投回的视图以原
// request_id 下发，带 npc_entity_id；B 线的视图对象不被改动。
func TestShopViewNearHandsOutAndAnswers(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true) // 2 m from the merchant
	merchant := r.ids["npc_fx_merchant"]
	if a := answers(r.step(shopViewReq("sv", "svc_fx_shop", merchant)), "sv"); len(a) != 0 {
		t.Fatalf("answered on the loop before the view: %v", a)
	}
	want := scene.ShopViewRequest{Character: 9, RequestID: "sv", NPC: uint64(merchant), ShopID: "svc_fx_shop"}
	if len(r.got) != 1 || r.got[0] != want {
		t.Fatalf("handed out %+v, want %+v", r.got, want)
	}
	view := &pb.ShopView{ShopId: "svc_fx_shop", Access: pb.ShopAccess_SHOP_ACCESS_OK, ConfigHash: "h",
		Offers: []*pb.ShopOffer{{OfferId: "o1"}}}
	r.sc.ShopViewed(r.tick(), r.got[0], view, 0)
	a := answers(r.fr.take(), "sv")
	if len(a) != 1 || a[0].GetShopView() == nil {
		t.Fatalf("replies %v, want one ShopView", a)
	}
	v := a[0].GetShopView()
	if v.GetNpcEntityId() != uint64(merchant) || v.GetShopId() != "svc_fx_shop" || v.GetAccess() != pb.ShopAccess_SHOP_ACCESS_OK ||
		v.GetSinValue() != 0 || len(v.GetOffers()) != 1 || v.GetConfigHash() != "h" {
		t.Fatalf("view %v", v)
	}
	if view.GetNpcEntityId() != 0 {
		t.Fatal("the viewer's view was changed in place")
	}
}

// 远处、NPC 不存在、npc_entity_id = 0、不是 NPC：1060，不交出。
func TestShopViewOutOfRange(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 23_000, Y: 25_000}, true) // 3 m: the shop reaches 2.5 m
	merchant := r.ids["npc_fx_merchant"]
	for name, id := range map[string]entity.ID{"far": merchant, "zero": 0, "missing": 404, "player": r.pl.ID} {
		wantError(t, r.step(shopViewReq(name, "svc_fx_shop", id)), name, pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	}
	if len(r.got) != 0 {
		t.Fatalf("handed out %+v", r.got)
	}
}

// shop_id 不是该 NPC 的 SHOP 服务（别家商店、该 NPC 的其他服务、别的 NPC 的服务、空）：1060，不交出。
func TestShopViewWrongShopID(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true)
	merchant := r.ids["npc_fx_merchant"]
	for _, id := range []string{"svc_kunlun_shop", "svc_fx_buyback", "svc_fx_warehouse", "svc_fx_transport", ""} {
		wantError(t, r.step(shopViewReq("w-"+id, id, merchant)), "w-"+id, pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	}
	courierNear := newShopRig(t, geom.Pt{X: 39_000, Y: 25_000}, true)
	wantError(t, courierNear.step(shopViewReq("c", "svc_fx_shop", courierNear.ids["npc_fx_courier"])), "c",
		pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	if len(r.got)+len(courierNear.got) != 0 {
		t.Fatalf("handed out %+v %+v", r.got, courierNear.got)
	}
}

// 循环外失败：投回的错误码以原 request_id 回 ErrorReply；没接线回 NOT_IMPLEMENTED；投回时玩家已不在本图
// 什么都不发。
func TestShopViewFailuresAnswer(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true)
	r.step(shopViewReq("sv", "svc_fx_shop", r.ids["npc_fx_merchant"]))
	r.sc.ShopViewed(r.tick(), r.got[0], nil, pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
	wantError(t, r.fr.take(), "sv", pb.ErrorCode_ERROR_CODE_UNAVAILABLE)

	gone := r.got[0]
	gone.Character = 77
	r.sc.ShopViewed(r.tick(), gone, &pb.ShopView{}, 0)
	if a := answers(r.fr.take(), "sv"); len(a) != 0 {
		t.Fatalf("answered a player not on the map: %v", a)
	}

	bare := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, false)
	wantError(t, bare.step(shopViewReq("nv", "svc_fx_shop", bare.ids["npc_fx_merchant"])), "nv",
		pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
}

// openView opens the merchant's shop on r and answers it with a view of one
// offer; it returns the ShopView sent.
func (r *shopRig) openView(req string) *pb.ShopView {
	r.t.Helper()
	r.got = nil
	r.step(shopViewReq(req, "svc_fx_shop", r.ids["npc_fx_merchant"]))
	if len(r.got) != 1 {
		r.t.Fatalf("%s: handed out %+v, want one request", req, r.got)
	}
	r.sc.ShopViewed(r.tick(), r.got[0], &pb.ShopView{ShopId: "svc_fx_shop", Offers: []*pb.ShopOffer{{OfferId: "o1"}}}, 0)
	a := answers(r.fr.take(), req)
	if len(a) != 1 || a[0].GetShopView() == nil {
		r.t.Fatalf("%s: replies %v, want one ShopView", req, a)
	}
	return a[0].GetShopView()
}

// 总指挥 2026-12-14：商店服务的 state_requirements 只挡购买、不挡打开；视图带打开那一刻按同一套状态判断
// （与购买前置检查一致，不计 NO_OPEN_ASSET_TRANSACTION）得到的第一个不满足项的错误码，可购买时为 UNSPECIFIED。
// 战斗中照常回商品，原因为 WORLD_IN_COMBAT；死亡为 WORLD_ENTITY_DEAD。
func TestShopViewCarriesPurchaseBlockedReason(t *testing.T) {
	stands := fixtureStands()
	stands[0].Services[1].Requires = []npc.Requirement{npc.OutOfCombat, npc.Alive, npc.NotChanneling,
		npc.NoOpenAssetTransaction, npc.NotMapTransfer}
	r := newShopRigWith(t, geom.Pt{X: 24_000, Y: 25_000}, true, stands)

	if v := r.openView("calm"); v.GetPurchaseBlockedReason() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED || len(v.GetOffers()) != 1 {
		t.Fatalf("calm: %v", v)
	}

	at := num.Millis(50 * (r.n + 1))
	r.pl.Combat.State = entity.CombatState{Active: true, Since: at, Last: at}
	v := r.openView("fight")
	if v.GetPurchaseBlockedReason() != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT || len(v.GetOffers()) != 1 ||
		v.GetOffers()[0].GetOfferId() != "o1" {
		t.Fatalf("in combat: %v", v)
	}

	r.pl.Combat.State = entity.CombatState{}
	r.pl.Alive, r.pl.Life = false, entity.LifeRespawnable
	if v := r.openView("dead"); v.GetPurchaseBlockedReason() != pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD {
		t.Fatalf("dead: %v", v)
	}
}

// 夹具商店只要求 ALIVE：战斗中仍可购买（与 TestAssetCommandsMeetTheServicesStateRequirements 一致）。
func TestShopViewBlockedReasonFollowsTheShopsOwnRequirements(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true)
	at := num.Millis(50 * (r.n + 1))
	r.pl.Combat.State = entity.CombatState{Active: true, Since: at, Last: at}
	if v := r.openView("fight"); v.GetPurchaseBlockedReason() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("a shop asking only ALIVE, in combat: %v", v)
	}
}
