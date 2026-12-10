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
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 传送目的地列表（P2-A15、P2-B12 他方请求②、ISS-281）：世界判 NPC 实体与距离（营地驿站 NPC 或界碑实体，
// 都按 NPC 服务建模），按该实体的 TRANSPORT 服务 ID 在循环外调 B 线列表，结果回到循环、按 proto 顺序给
// 已发现的条目叠加世界状态原因（现在只有 IN_COMBAT），以 TeleportDestinationsView（1105）下发，信封
// request_id 原样带回。npc_entity_id = 0 一律 1060。

type listCall struct {
	c       port.CharacterID
	service string
}

// fakeLister is the B line's destination list; err (nil: the list) is its answer.
type fakeLister struct {
	mu    sync.Mutex
	calls []listCall
	list  []*pb.TeleportDestination
	err   error
}

func (f *fakeLister) TeleportDestinations(_ context.Context, c port.CharacterID, service string) ([]*pb.TeleportDestination, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, listCall{c: c, service: service})
	if f.err != nil {
		return nil, f.err
	}
	return f.list, nil
}

func (f *fakeLister) got() []listCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]listCall(nil), f.calls...)
}

func twoDestinations() []*pb.TeleportDestination {
	return []*pb.TeleportDestination{
		{DestinationId: "route_city_marsh", NameKey: "loc.a", RegionId: "qingqiu", Discovered: true, Cost: 50,
			CurrencyId: "spirit_stone", RiskId: "field", BlockReason: pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE},
		{DestinationId: "route_city_void", NameKey: "loc.b", RegionId: "heishui", Cost: 80, CurrencyId: "spirit_stone",
			RiskId: "field", BlockReason: pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_DISCOVERED},
	}
}

// listRig is the travel rig with the lister wired; character 9 stands
// next to the courier in test_city.
func listRig(t *testing.T, f *fakeLister) (*travelRig, entity.ID) {
	t.Helper()
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Teleports = f })
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	return r, r.courier()
}

// courier is the entity ID of test_city's transport NPC.
func (r *travelRig) courier() entity.ID {
	var id entity.ID
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) {
		for _, e := range sc.Entities().All() {
			if e.Kind == entity.NPC {
				id = e.ID
			}
		}
	})
	return id
}

// askList sends a TeleportDestinationsRequest for npc and returns what
// came back for it within a few steps.
func (r *travelRig) askList(npc entity.ID) []*pb.Envelope {
	r.t.Helper()
	r.dl.take("c-9")
	r.send(&pb.Envelope{RequestId: "tl", Payload: &pb.Envelope_TeleportDestinationsRequest{
		TeleportDestinationsRequest: &pb.TeleportDestinationsRequest{NpcEntityId: uint64(npc)}}})
	var out []*pb.Envelope
	for range 50 {
		r.settle(1)
		for _, env := range r.dl.take("c-9") {
			if env.GetRequestId() == "tl" {
				out = append(out, env)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return out
}

func listView(t *testing.T, got []*pb.Envelope) *pb.TeleportDestinationsView {
	t.Helper()
	if len(got) != 1 || got[0].GetTeleportDestinationsView() == nil {
		t.Fatalf("replies %v, want one TeleportDestinationsView", got)
	}
	return got[0].GetTeleportDestinationsView()
}

func listError(t *testing.T, got []*pb.Envelope, want pb.ErrorCode) {
	t.Helper()
	if codes := errorCodes(got); len(got) != 1 || len(codes) != 1 || codes[0] != want {
		t.Fatalf("replies %v (errors %v), want one %v", got, codes, want)
	}
}

// 正常：按 NPC 的 TRANSPORT 服务 ID 调列表（角色、服务 ID），原样按序下发；信封带回 request_id，视图带
// npc_entity_id 与配置哈希。
func TestTeleportDestinationsListed(t *testing.T) {
	f := &fakeLister{list: twoDestinations()}
	r, courier := listRig(t, f)
	v := listView(t, r.askList(courier))
	if calls := f.got(); len(calls) != 1 || calls[0] != (listCall{c: 9, service: "svc_hf_transport"}) {
		t.Fatalf("list calls %+v", calls)
	}
	if v.GetNpcEntityId() != uint64(courier) || v.GetConfigHash() != r.rt.bundle.Combat.Params.ConfigHash {
		t.Fatalf("view npc %d hash %q", v.GetNpcEntityId(), v.GetConfigHash())
	}
	d := v.GetDestinations()
	if len(d) != 2 || d[0].GetDestinationId() != "route_city_marsh" || d[1].GetDestinationId() != "route_city_void" ||
		d[0].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE || d[0].GetCost() != 50 ||
		d[1].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_DISCOVERED || d[1].GetDiscovered() {
		t.Fatalf("destinations %v", d)
	}
}

// 战斗中：已发现的条目叠加 IN_COMBAT，未发现的保持 NOT_DISCOVERED；B 线给的列表本身不被改动。
func TestTeleportDestinationsInCombat(t *testing.T) {
	f := &fakeLister{list: twoDestinations()}
	r, courier := listRig(t, f)
	r.onMap(cityMap, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(9)
		e.Combat.State = entity.CombatState{Active: true, Session: 1, Since: tk.At, Last: tk.At, PVP: true}
	})
	d := listView(t, r.askList(courier)).GetDestinations()
	if len(d) != 2 || d[0].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_IN_COMBAT ||
		d[1].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_DISCOVERED {
		t.Fatalf("destinations %v", d)
	}
	if f.list[0].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE {
		t.Fatal("the lister's list was changed in place")
	}
}

// 距离过远：1060，不调列表。
func TestTeleportDestinationsOutOfRange(t *testing.T) {
	f := &fakeLister{list: twoDestinations()}
	r, courier := listRig(t, f)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 9000})
	listError(t, r.askList(courier), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	if calls := f.got(); len(calls) != 0 {
		t.Fatalf("listed out of range: %+v", calls)
	}
}

// ISS-281：npc_entity_id = 0（没有世界地图远程入口）与不是 NPC 的实体：1060，不调列表。
func TestTeleportDestinationsNeedAnNPC(t *testing.T) {
	f := &fakeLister{list: twoDestinations()}
	r, _ := listRig(t, f)
	listError(t, r.askList(0), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	e, _ := r.playerOn(cityMap, 9)
	listError(t, r.askList(e.ID), pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE)
	if calls := f.got(); len(calls) != 0 {
		t.Fatalf("listed without an NPC: %+v", calls)
	}
}

// 列表失败：确定失败（*port.Error，如未知服务由装配映射成的 INTERNAL）回它的码；其他错误（数据库）回
// UNAVAILABLE；没接列表回 NOT_IMPLEMENTED。
func TestTeleportDestinationsFailures(t *testing.T) {
	f := &fakeLister{err: port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "unknown service")}
	r, courier := listRig(t, f)
	listError(t, r.askList(courier), pb.ErrorCode_ERROR_CODE_INTERNAL)
	f.mu.Lock()
	f.err = errors.New("db down")
	f.mu.Unlock()
	listError(t, r.askList(courier), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)

	bare := travelHarness(t)
	bare.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	listError(t, bare.askList(bare.courier()), pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
}

// ISS-281：传送命令 npc_entity_id = 0 同样在世界被拒 1060（拒绝交内核存档，不扣费）。
func TestTeleportWithoutAnNPCRefused(t *testing.T) {
	r := travelHarness(t)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	r.send(&pb.Envelope{RequestId: "tp0", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "tp0",
		Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT,
		Body: &pb.AssetCommand_Teleport{Teleport: &pb.Teleport{DestinationId: "route_city_marsh", ExpectedPrice: 50,
			CurrencyId: "spirit_stone"}}}}})
	r.settle(5)
	r.kernel.mu.Lock()
	defer r.kernel.mu.Unlock()
	if len(r.kernel.reqs) != 1 || r.kernel.reqs[0].Refused != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		t.Fatalf("kernel requests %+v, want one refused with 1060", r.kernel.reqs)
	}
}
