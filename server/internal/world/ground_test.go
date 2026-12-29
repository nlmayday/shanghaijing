package world

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// fakeGround answers the ground drop transactions and records the calls.
type fakeGround struct {
	mu      sync.Mutex
	picks   []lootplan.PickupRequest
	expires []lootplan.ExpireRequest
	lives   []port.MapInstanceID
	pick    func(n int, r lootplan.PickupRequest) (*pb.AssetCommandResult, error)
	live    []lootplan.GroundDropRecord
	// liveOf, when set, is the only map instance with live drops.
	liveOf port.MapInstanceID
	// asked, when set, receives each LiveDrops map instance (a test signal).
	asked chan port.MapInstanceID
}

func (f *fakeGround) Pickup(_ context.Context, r lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.picks = append(f.picks, r)
	return f.pick(len(f.picks), r)
}

func (f *fakeGround) Expire(_ context.Context, r lootplan.ExpireRequest) (lootplan.ExpireResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expires = append(f.expires, r)
	return lootplan.ExpireResult{DropID: r.DropID, State: lootplan.StateExpired}, nil
}

func (f *fakeGround) LiveDrops(_ context.Context, m port.MapInstanceID) ([]lootplan.GroundDropRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lives = append(f.lives, m)
	if f.asked != nil {
		f.asked <- m
	}
	if f.liveOf != "" && m != f.liveOf {
		return nil, nil
	}
	return f.live, nil
}

func picked(r lootplan.PickupRequest) *pb.AssetCommandResult {
	return &pb.AssetCommandResult{RequestId: r.RequestID, Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS}
}

// The ground rules come from LOOT-GROUND-V1 (ISS-287: 3 m; ISS-286: 30 s
// warning lead) and the unknown-query backoff.
func TestRuntimeBindsGroundRules(t *testing.T) {
	r := handoffHarness(t)
	g := r.rt.ground
	if g == nil || g.PickupRange != 3000 || g.WarningLead != 30_000 || g.RetryMs != int64(r.rt.relocBackoff) ||
		g.Kind == nil || len(g.Names) == 0 {
		t.Fatalf("ground rules %+v", g)
	}
}

// Each drop of a pickup is its own transaction; an unknown outcome is
// resent with the same request ID (the kernel's idempotency key) after the
// backoff, a result ends the resends.
func TestPickupResendsUnknownPerDrop(t *testing.T) {
	f := &fakeGround{pick: func(n int, r lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
		if n == 2 {
			return nil, context.DeadlineExceeded
		}
		return picked(r), nil
	}}
	r := groundHarness(t, f)
	p := &pauses{}
	r.s.pause = p.wait
	outs := r.s.pickupAll(context.Background(), scene.PickupRequest{Character: 9, RequestID: "q", Drops: []int64{1, 2}})
	if len(outs) != 2 || outs[0].DropID != 1 || outs[1].DropID != 2 || outs[1].Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("outcomes %+v", outs)
	}
	if len(f.picks) != 3 || f.picks[1].DropID != 2 || f.picks[2].DropID != 2 || f.picks[2].RequestID != "q" {
		t.Fatalf("calls %+v", f.picks)
	}
	if got := p.got(); len(got) != 1 {
		t.Fatalf("pauses %v", got)
	}
}

// Without a wired B line pickups are refused UNAVAILABLE (the S05 stub).
func TestGroundDefaultsToUnavailable(t *testing.T) {
	r := handoffHarness(t)
	outs := r.s.pickupAll(context.Background(), scene.PickupRequest{Character: 9, RequestID: "q", Drops: []int64{1}})
	if len(outs) != 1 || port.CodeOf(outs[0].Err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("outcomes %+v", outs)
	}
}

// A starting loop loads its live drops from the database (LiveDrops by map
// instance) and an overdue one is expired through the B line.
func TestLoopStartRestoresAndExpires(t *testing.T) {
	now := epoch.UnixMilli()
	f := &fakeGround{liveOf: port.MapInstanceID(cityMap + "#1"), live: []lootplan.GroundDropRecord{
		{DropID: 1, DeathEvent: 5, Kind: lootplan.RollMaterial, ItemID: 11, TemplateID: "mat_ref_lq", Amount: 1,
			Owner: lootplan.Owner{Kind: lootplan.OwnerNone}, State: lootplan.StatePublic, ExpiresAtUnixMs: now + 60_000},
		{DropID: 2, DeathEvent: 5, Kind: lootplan.RollMaterial, ItemID: 12, TemplateID: "mat_ref_lq", Amount: 1,
			Owner: lootplan.Owner{Kind: lootplan.OwnerNone}, State: lootplan.StatePublic, ExpiresAtUnixMs: now - 1},
	}}
	r := groundHarness(t, f)
	in := r.s.instances[cityMap]
	r.awaitDropsLoaded(cityMap)
	r.settle(20)
	var n int
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) { n = sc.GroundDrops() })
	f.mu.Lock()
	defer f.mu.Unlock()
	if n := slices.Index(f.lives, in.id); n < 0 || slices.Contains(f.lives[n+1:], in.id) {
		t.Fatalf("LiveDrops calls %v, want %s once", f.lives, in.id)
	}
	if len(f.expires) != 1 || f.expires[0].DropID != 2 {
		t.Fatalf("expiries %+v", f.expires)
	}
	if n != 1 {
		t.Fatalf("%d drops on the ground, want 1", n)
	}
}
