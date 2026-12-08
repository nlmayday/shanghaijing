package scene_test

import (
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

type assetKernel struct {
	mu    sync.Mutex
	subs  []func(port.AssetReply)
	views []port.AssetRequest
}

func (k *assetKernel) SubmitAsset(_ port.AssetRequest, done func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.subs = append(k.subs, done)
	return nil
}

func (k *assetKernel) LoadAssetView(req port.AssetRequest, _ func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.views = append(k.views, req)
	return nil
}

type assetDownlink struct {
	mu  sync.Mutex
	out []*pb.Envelope
}

func (d *assetDownlink) Send(_ port.ConnID, o port.Outbound) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.out = append(d.out, o.Envelope)
	return nil
}

func (d *assetDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

func (d *assetDownlink) take() []*pb.Envelope {
	d.mu.Lock()
	defer d.mu.Unlock()
	got := d.out
	d.out = nil
	return got
}

// P2-B04: the map loop takes asset payloads to its asset gateway, answers
// "in progress" at once and sends the kernel's result on a later tick; a
// character leaving the map loses its marks.
func TestAssetCommandsGoThroughTheLoopsGate(t *testing.T) {
	clk := clock.NewFake(epoch)
	k, dl := &assetKernel{}, &assetDownlink{}
	g, err := assets.New(assets.Config{Kernel: k, Downlink: dl})
	if err != nil {
		t.Fatal(err)
	}
	sc := newScene(t, flat{}, scene.Config{Assets: g})
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 64}, clk, sc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c-9", Alive: true,
		Move: move.NewMover(geom.Pt{X: 10_000, Y: 10_000}, 0, num.Millis(epoch.UnixMilli()))}); err != nil {
		t.Fatal(err)
	}
	tick := func() { clk.Advance(z.Interval()); z.Pump() }
	cmd := func(c port.CharacterID, req string) port.Command {
		return port.Command{Character: c, Conn: "c-9", Envelope: &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{
			AssetCommand: &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"1"}}}}}
	}
	z.Post(cmd(9, "r-1"))
	z.Post(cmd(404, "r-x")) // not in this map: ignored
	tick()
	if got := dl.take(); len(got) != 1 || got[0].GetAssetViewSync() == nil || len(k.subs) != 1 {
		t.Fatalf("accept: sent %v, kernel got %d", got, len(k.subs))
	}
	k.subs[0](port.AssetReply{Result: &pb.AssetCommandResult{RequestId: "r-1", Result: pb.AssetResult_ASSET_RESULT_SUCCESS}})
	tick()
	if got := dl.take(); len(got) != 1 || got[0].GetAssetCommandResult().GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("result not sent by the loop: %v", got)
	}
	sc.RefreshAssets(9, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS})
	if len(k.views) != 1 {
		t.Fatal("refresh did not reload the view")
	}
	z.Post(cmd(9, "r-2"))
	tick()
	if _, ok := sc.Leave(zone.Tick{Seq: 99, At: num.Millis(clk.Now().UnixMilli())}, 9, "c-9", false); !ok {
		t.Fatal("leave refused")
	}
	if g.PendingCount(9) != 0 {
		t.Error("marks kept after the character left the map")
	}
}
