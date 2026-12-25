package world

import (
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type kernelCalls struct {
	mu    sync.Mutex
	subs  []port.AssetRequest
	views []port.AssetRequest
}

func (k *kernelCalls) SubmitAsset(req port.AssetRequest, _ func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.subs = append(k.subs, req)
	return nil
}

func (k *kernelCalls) LoadAssetView(req port.AssetRequest, _ func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.views = append(k.views, req)
	return nil
}

func (k *kernelCalls) counts() (int, int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.subs), len(k.views)
}

// P2-B04: with an asset kernel wired, an open map's loop takes the
// character's asset commands and view requests to it, and a refresh notice
// reloads the view of a character in the map.
func TestAssetPayloadsReachTheKernelThroughTheMapLoop(t *testing.T) {
	h := newHarness(t, newMemStore(), epoch)
	k := &kernelCalls{}
	s, err := NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: h.rt, Assets: k})
	if err != nil {
		t.Fatal(err)
	}
	h.s = s
	if _, err := h.join(9, "c-9"); err != nil {
		t.Fatal(err)
	}
	h.dl.take("c-9")
	err = s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "v-1",
		Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{}}}})
	if err != nil {
		t.Fatal(err)
	}
	err = s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "r-1",
		Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "r-1",
			Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"1"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	h.step()
	if subs, views := k.counts(); subs != 1 || views != 1 {
		t.Fatalf("kernel got %d commands, %d views", subs, views)
	}
	if err := s.RefreshAssets(9, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}); err != nil {
		t.Fatal(err)
	}
	h.step()
	if _, views := k.counts(); views != 2 {
		t.Fatalf("refresh did not reload the view: %d loads", views)
	}
	if err := s.RefreshAssets(404, nil); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Errorf("refresh of a character in no map: %v", err)
	}
	// An automatic quest submit (domain/reward's Deliverer) reaches the
	// character's loop: its asset views are reloaded there.
	if err := s.RewardDelivered(9, &pb.AssetCommandResult{RequestId: "quest-submit:1",
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS}); err != nil {
		t.Fatal(err)
	}
	h.step()
	if _, views := k.counts(); views != 3 {
		t.Fatalf("a delivered reward did not reload the view: %d loads", views)
	}
	if err := s.RewardDelivered(404, &pb.AssetCommandResult{}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Errorf("delivered reward of a character in no map: %v", err)
	}
}
