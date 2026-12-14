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

// 出售预览（P2-B11 他方请求）：世界判 NPC、距离与该 NPC 的 BUYBACK 服务，循环外经 port.SellPreviewer 读库，
// 结果回到循环以 ShopSellPreview（1104）下发，信封 request_id 原样带回。确定失败（*port.Error）回它的码，
// 其他错误或空预览回 UNAVAILABLE；没接 SellPreviewer 时用 port.UnavailableSellPreviews，同样回 UNAVAILABLE。
// 测试城的驿站 NPC 另有一个 BUYBACK 服务 svc_hf_buyback（3 米）。

type saleCall struct {
	c     port.CharacterID
	items []string
}

type fakeSales struct {
	mu      sync.Mutex
	calls   []saleCall
	preview *pb.ShopSellPreview
	err     error
}

func (f *fakeSales) SellPreview(_ context.Context, c port.CharacterID, items []*pb.ItemAmount) (*pb.ShopSellPreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := saleCall{c: c}
	for _, it := range items {
		call.items = append(call.items, it.GetItemId())
	}
	f.calls = append(f.calls, call)
	if f.err != nil {
		return nil, f.err
	}
	return f.preview, nil
}

func (f *fakeSales) got() []saleCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]saleCall(nil), f.calls...)
}

func (f *fakeSales) set(p *pb.ShopSellPreview, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.preview, f.err = p, err
}

func saleRig(t *testing.T, f port.SellPreviewer) (*travelRig, entity.ID) {
	t.Helper()
	r := travelHarnessDeps(t, nil, func(d *Deps) {
		if f != nil {
			d.SellPreviews = f
		}
	})
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	return r, r.courier()
}

// askSale sends a ShopSellPreviewRequest and returns what came back for it.
func (r *travelRig) askSale(npc entity.ID, items ...string) []*pb.Envelope {
	r.t.Helper()
	r.dl.take("c-9")
	in := &pb.ShopSellPreviewRequest{NpcEntityId: uint64(npc)}
	for _, id := range items {
		in.Items = append(in.Items, &pb.ItemAmount{ItemId: id, Amount: 1})
	}
	r.send(&pb.Envelope{RequestId: "sp", Payload: &pb.Envelope_ShopSellPreviewRequest{ShopSellPreviewRequest: in}})
	var out []*pb.Envelope
	for range 50 {
		r.settle(1)
		for _, env := range r.dl.take("c-9") {
			if env.GetRequestId() == "sp" {
				out = append(out, env)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return out
}

func TestSellPreviewServed(t *testing.T) {
	f := &fakeSales{preview: &pb.ShopSellPreview{Total: 7, Sellable: true, BuybackCount: 12, BuybackLimit: 12,
		EvictCount: 1, Lines: []*pb.ShopSellLine{{ItemId: "i1", Amount: 1, UnitPrice: 7, Subtotal: 7}}}}
	r, courier := saleRig(t, f)
	got := r.askSale(courier, "i1")
	if len(got) != 1 || got[0].GetShopSellPreview() == nil {
		t.Fatalf("replies %v, want one ShopSellPreview", got)
	}
	if p := got[0].GetShopSellPreview(); p.GetEvictCount() != 1 || p.GetTotal() != 7 || len(p.GetLines()) != 1 {
		t.Fatalf("preview %v", p)
	}
	if calls := f.got(); len(calls) != 1 || calls[0].c != 9 || len(calls[0].items) != 1 || calls[0].items[0] != "i1" {
		t.Fatalf("previewer calls %+v", calls)
	}
}

func TestSellPreviewRefusedInTheWorld(t *testing.T) {
	f := &fakeSales{preview: &pb.ShopSellPreview{}}
	r, courier := saleRig(t, f)
	listError(t, r.askSale(0, "i1"), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 9000})
	listError(t, r.askSale(courier, "i1"), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	if calls := f.got(); len(calls) != 0 {
		t.Fatalf("previewer called: %+v", calls)
	}
}

func TestSellPreviewFailures(t *testing.T) {
	f := &fakeSales{err: port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "bad")}
	r, courier := saleRig(t, f)
	listError(t, r.askSale(courier, "i1"), pb.ErrorCode_ERROR_CODE_INTERNAL)
	f.set(nil, errors.New("db down"))
	listError(t, r.askSale(courier, "i1"), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
	f.set(nil, nil) // a nil preview without an error is a dependency failure too
	listError(t, r.askSale(courier, "i1"), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)

	bare, c := saleRig(t, nil)
	listError(t, bare.askSale(c, "i1"), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
}
