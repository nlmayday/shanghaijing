package world

import (
	"context"
	"errors"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// 商店视图（P2-B10 他方请求②）：世界判 NPC、距离与 shop_id 归属，循环外经 port.ShopViewer 读库，结果回到
// 循环以 ShopView（1103）下发，信封 request_id 原样带回、视图带 npc_entity_id。确定失败（*port.Error）回它
// 的码，其他错误回 UNAVAILABLE；没接 ShopViewer 时用 port.UnavailableShops，同样回 UNAVAILABLE。测试城的
// 驿站 NPC 另有一个 SHOP 服务 svc_hf_shop（3 米）。

type shopCall struct {
	c    port.CharacterID
	shop string
}

type fakeShops struct {
	mu    sync.Mutex
	calls []shopCall
	view  *pb.ShopView
	err   error
}

func (f *fakeShops) ShopView(_ context.Context, c port.CharacterID, shopID string) (*pb.ShopView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, shopCall{c: c, shop: shopID})
	if f.err != nil {
		return nil, f.err
	}
	return f.view, nil
}

func (f *fakeShops) got() []shopCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]shopCall(nil), f.calls...)
}

func (f *fakeShops) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func shopRig(t *testing.T, f port.ShopViewer) (*travelRig, entity.ID) {
	t.Helper()
	r := travelHarnessDeps(t, nil, func(d *Deps) {
		if f != nil {
			d.Shops = f
		}
	})
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	return r, r.courier()
}

// askShop sends a ShopViewRequest and returns what came back for it.
func (r *travelRig) askShop(shopID string, npc entity.ID) []*pb.Envelope {
	r.t.Helper()
	r.dl.take("c-9")
	r.send(&pb.Envelope{RequestId: "sv", Payload: &pb.Envelope_ShopViewRequest{
		ShopViewRequest: &pb.ShopViewRequest{ShopId: shopID, NpcEntityId: uint64(npc)}}})
	var out []*pb.Envelope
	for range 50 {
		r.settle(1)
		for _, env := range r.dl.take("c-9") {
			if env.GetRequestId() == "sv" {
				out = append(out, env)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return out
}

func TestShopViewServed(t *testing.T) {
	f := &fakeShops{view: &pb.ShopView{ShopId: "svc_hf_shop", Access: pb.ShopAccess_SHOP_ACCESS_OK, ConfigHash: "h",
		Offers: []*pb.ShopOffer{{OfferId: "o1"}}}}
	r, courier := shopRig(t, f)
	got := r.askShop("svc_hf_shop", courier)
	if len(got) != 1 || got[0].GetShopView() == nil {
		t.Fatalf("replies %v, want one ShopView", got)
	}
	v := got[0].GetShopView()
	if v.GetNpcEntityId() != uint64(courier) || v.GetShopId() != "svc_hf_shop" || len(v.GetOffers()) != 1 ||
		v.GetAccess() != pb.ShopAccess_SHOP_ACCESS_OK {
		t.Fatalf("view %v", v)
	}
	if calls := f.got(); len(calls) != 1 || calls[0] != (shopCall{c: 9, shop: "svc_hf_shop"}) {
		t.Fatalf("viewer calls %+v", calls)
	}
}

func TestShopViewRefusedInTheWorld(t *testing.T) {
	f := &fakeShops{view: &pb.ShopView{}}
	r, courier := shopRig(t, f)
	listError(t, r.askShop("svc_hf_transport", courier), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	listError(t, r.askShop("svc_kunlun_shop", courier), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	listError(t, r.askShop("svc_hf_shop", 0), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 9000})
	listError(t, r.askShop("svc_hf_shop", courier), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	if calls := f.got(); len(calls) != 0 {
		t.Fatalf("viewer called: %+v", calls)
	}
}

func TestShopViewFailures(t *testing.T) {
	f := &fakeShops{err: port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "unknown shop")}
	r, courier := shopRig(t, f)
	listError(t, r.askShop("svc_hf_shop", courier), pb.ErrorCode_ERROR_CODE_INTERNAL)
	f.fail(errors.New("db down"))
	listError(t, r.askShop("svc_hf_shop", courier), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
	f.fail(nil) // a nil view without an error is a dependency failure too
	f.mu.Lock()
	f.view = nil
	f.mu.Unlock()
	listError(t, r.askShop("svc_hf_shop", courier), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)

	bare, c := shopRig(t, nil)
	listError(t, bare.askShop("svc_hf_shop", c), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
}
