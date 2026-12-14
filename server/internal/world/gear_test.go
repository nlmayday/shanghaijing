package world

import (
	"context"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// 穿戴快照（P2-B07）：进世界前同步读一次身上装备（带容器版本）放进出战配置，读不到拒绝进入（UNAVAILABLE）；
// 穿戴或卸下提交后循环外重读，较新的版本投回角色当前所在的循环；比较请求循环外读物品，结果回循环作答。

type fakeEquipment struct {
	mu     sync.Mutex
	gear   port.Gear
	err    error
	gears  int
	pieces []string
	piece  port.GearPiece
	perr   error
}

func (f *fakeEquipment) Gear(_ context.Context, _ port.CharacterID) (port.Gear, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gears++
	return f.gear, f.err
}

func (f *fakeEquipment) Piece(_ context.Context, _ port.CharacterID, id string) (port.GearPiece, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pieces = append(f.pieces, id)
	return f.piece, f.perr
}

func (f *fakeEquipment) set(g port.Gear) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gear = g
}

func (f *fakeEquipment) counts() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gears, append([]string(nil), f.pieces...)
}

func gearRig(t *testing.T, f *fakeEquipment) *travelRig {
	t.Helper()
	return travelHarnessDeps(t, nil, func(d *Deps) { d.Equipment = f })
}

func TestGearReadOnJoinAndReload(t *testing.T) {
	f := &fakeEquipment{gear: port.Gear{Version: 4}}
	r := gearRig(t, f)
	if n, _ := f.counts(); n != 1 {
		t.Fatalf("gear read %d times on join", n)
	}
	e, ok := r.playerOn(cityMap, 9)
	if !ok || !e.Skills.GearLoaded || e.Skills.Gear.Version != 4 {
		t.Fatalf("joined loadout gear %+v loaded %v", e.Skills.Gear, e.Skills.GearLoaded)
	}
	f.set(port.Gear{Version: 6})
	r.s.reloadGear(9)
	for range 50 {
		r.settle(1)
		if e, _ = r.playerOn(cityMap, 9); e.Skills.Gear.Version == 6 {
			break
		}
	}
	if e.Skills.Gear.Version != 6 {
		t.Fatalf("reloaded gear version %d, want 6", e.Skills.Gear.Version)
	}
}

func TestGearJoinRefusedWithoutGear(t *testing.T) {
	f := &fakeEquipment{err: port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "db down")}
	src, maps := handoffFixture(t)
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	h.s, err = NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: rt, Equipment: f})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.join(9, "c-9"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("join without the gear: %v, want UNAVAILABLE", err)
	}
}

func TestGearCompareServed(t *testing.T) {
	f := &fakeEquipment{gear: port.Gear{Version: 1}, piece: port.GearPiece{InstanceID: "55"}}
	r := gearRig(t, f)
	r.dl.take("c-9")
	r.send(&pb.Envelope{RequestId: "cmp", Payload: &pb.Envelope_ItemCompareRequest{ItemCompareRequest: &pb.ItemCompareRequest{ItemId: "55"}}})
	var got []*pb.Envelope
	for range 50 {
		r.settle(1)
		for _, env := range r.dl.take("c-9") {
			if env.GetRequestId() == "cmp" {
				got = append(got, env)
			}
		}
		if len(got) > 0 {
			break
		}
	}
	if _, ids := f.counts(); len(ids) != 1 || ids[0] != "55" {
		t.Fatalf("piece reads %v", ids)
	}
	if len(got) != 1 || got[0].GetItemCompareReply() == nil || got[0].GetItemCompareReply().GetItemId() != "55" {
		t.Fatalf("replies %v", got)
	}
}
