package world

import (
	"context"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A15 fixture points (testdata/handoff): test_marsh's camp waystone
// (30 m, 50 m, discover radius 3 m) and its respawn point; test_city's
// transport NPC stands at (24 m, 26 m).
var (
	marshWaystone = geom.Pt{X: 30_000, Y: 50_000}
	marshRespawn  = geom.Pt{X: 9_000, Y: 48_000}
	courierStand  = geom.Pt{X: 24_000, Y: 26_000}
)

// fakeWaystones is the B line's waystone activation (P2-B12).
type fakeWaystones struct {
	mu    sync.Mutex
	calls []port.WaystoneActivation
	fail  error
}

func (f *fakeWaystones) ActivateWaystone(_ context.Context, a port.WaystoneActivation) (port.WaystoneResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, a)
	if f.fail != nil {
		return port.WaystoneResult{}, f.fail
	}
	return port.WaystoneResult{FirstActivation: len(f.calls) == 1}, nil
}

func (f *fakeWaystones) list() []port.WaystoneActivation {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]port.WaystoneActivation(nil), f.calls...)
}

type travelRig struct {
	*handoffRig
	ways *fakeWaystones
}

// travelHarness is handoffHarness with the waystone activation wired;
// character 9 starts in test_city at its arrival point.
func travelHarness(t *testing.T) *travelRig {
	t.Helper()
	return travelHarnessWith(t, nil)
}

// travelHarnessWith is travelHarness after patch edited the fixture rows
// (nil: none).
func travelHarnessWith(t *testing.T, patch func(fixtureSource)) *travelRig {
	t.Helper()
	return travelHarnessDeps(t, patch, nil)
}

// travelHarnessDeps is travelHarnessWith after deps edited the service's
// dependencies (nil: none) before the service is built.
func travelHarnessDeps(t *testing.T, patch func(fixtureSource), deps func(*Deps)) *travelRig {
	t.Helper()
	src, maps := handoffFixture(t)
	if patch != nil {
		patch(src)
	}
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	r := &travelRig{handoffRig: &handoffRig{reloc: &fakeRelocator{}, kernel: &heldKernel{}}, ways: &fakeWaystones{}}
	r.harness = &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	d := Deps{Clock: r.clk, Downlink: r.dl, Store: r.store, Telemetry: r.ev, Runtime: rt,
		Assets: r.kernel, Relocator: r.reloc, Waystones: r.ways}
	if deps != nil {
		deps(&d)
	}
	r.s, err = NewService(d)
	if err != nil {
		t.Fatal(err)
	}
	r.store.rows[9] = port.CharacterState{Character: 9, Map: cityMap, PosXMM: int32(cityArrival.X), PosYMM: int32(cityArrival.Y),
		HP: 1000, MP: 1000, SnapshotUnixMs: 1}
	if _, err := r.join(9, "c-9"); err != nil {
		t.Fatal(err)
	}
	r.dl.take("c-9")
	return r
}

// toMarsh walks character 9 through the city exit into test_marsh.
func (r *travelRig) toMarsh() {
	r.t.Helper()
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		r.t.Fatalf("still on %s", r.mapOf(9))
	}
	r.dl.take("c-9")
}

func (r *travelRig) send(env *pb.Envelope) {
	r.t.Helper()
	if err := r.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: env}); err != nil {
		r.t.Fatal(err)
	}
}

// P2-A15：装配读入回城规则、各图营地界碑（只取 is_waystone，标记点取地图 LANDMARK）与从该图出发的传送路线
// （落点取目的图出生点；目的图不在本进程运行的保留并标为不可达）。
func TestAssembleBindsTravel(t *testing.T) {
	src, maps := handoffFixture(t)
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	if hk, ok := rt.recall.Of(travel.Hotkey); !ok || hk.Channel != 10_000 {
		t.Fatalf("recall key %+v %v", hk, ok)
	}
	// P2-S07e: the plain landmark lm_marsh_view (marker enabled) is bound too, marked Plain.
	ws := rt.waystones[marshMap]
	if len(ws) != 2 || ws[0].ID != "lm_marsh_camp" || ws[0].Center != marshWaystone || ws[0].RadiusMM != 3000 || ws[0].Plain ||
		ws[1].ID != "lm_marsh_view" || !ws[1].Plain {
		t.Fatalf("marsh waystones %+v", ws)
	}
	tp := rt.teleports[cityMap]
	if d := tp["route_city_marsh"]; d.Map != marshMap || d.Arrival != marshArrival || d.Here || !d.Runs {
		t.Fatalf("route_city_marsh %+v", d)
	}
	if d, ok := tp["route_city_void"]; !ok || d.Runs {
		t.Fatalf("route_city_void %+v %v", d, ok)
	}
	if d := rt.teleports[marshMap]["route_marsh_camp"]; !d.Here || d.Arrival != marshArrival {
		t.Fatalf("route_marsh_camp %+v", d)
	}
}

// P2-A15：读条完成后经 B 线位置类事务（原因 RECALL，源图与目的图都是本图，落点营地复活点）提交，提交后
// 角色出现在营地；离图再进得到的是这个位置。
func TestRecallCommitsThroughTheRelocator(t *testing.T) {
	r := travelHarness(t)
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 45_000, Y: 50_000})
	before := len(r.reloc.list())
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	var e entity.Entity
	for range 400 {
		r.settle(1)
		if e, _ = r.playerOn(marshMap, 9); e.Move.Pos() == marshRespawn {
			break
		}
	}
	if e.Move.Pos() != marshRespawn {
		t.Fatalf("recall left the player at %v, want %v", e.Move.Pos(), marshRespawn)
	}
	calls := r.reloc.list()[before:]
	if len(calls) != 1 || calls[0].Reason != pb.MapTransferReason_MAP_TRANSFER_REASON_RECALL || calls[0].From != marshMap ||
		calls[0].To != marshMap || calls[0].PosXMM != int32(marshRespawn.X) || calls[0].PosYMM != int32(marshRespawn.Y) ||
		calls[0].RequestID == "" {
		t.Fatalf("position transactions %+v", calls)
	}
}

// P2-A15：第一次徒步走进营地界碑范围：经 B 线事务激活一次（幂等键按角色与界碑）；再次走进不重复。
// 普通地标不激活。
func TestWaystoneActivatedThroughTheBLine(t *testing.T) {
	r := travelHarness(t)
	r.toMarsh()
	walkTo := func(from geom.Pt, angle uint32, seq uint32) {
		r.placeAt(marshMap, 9, from)
		// The claim starts where the character was put: after the MAP_CHANGE
		// arrival only a claim near it moves the character (arrival_claim.go).
		r.send(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: seq,
			Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: angle}},
			ReportedPosition: &pb.Vec2{XMm: int32(from.X), YMm: int32(from.Y)}}}})
		r.settle(40)
		r.send(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: seq + 1}}})
		r.settle(5)
	}
	walkTo(geom.Pt{X: 24_000, Y: 50_000}, 0, 10)
	calls := r.ways.list()
	if len(calls) != 1 || calls[0].Character != 9 || calls[0].LandmarkID != "lm_marsh_camp" || calls[0].Map != marshMap ||
		calls[0].RequestID == "" {
		t.Fatalf("activations %+v", calls)
	}
	walkTo(geom.Pt{X: 24_000, Y: 50_000}, 0, 20)
	walkTo(geom.Pt{X: 45_000, Y: 50_000}, 0, 30) // the plain landmark at 50 m
	// P2-S07e: the plain landmark is recorded as a discovery (Plain), never as a waystone activation.
	got := r.ways.list()
	if len(got) != 2 || got[0].Plain || got[1].LandmarkID != "lm_marsh_view" || !got[1].Plain {
		t.Fatalf("activated again, or the plain landmark not discovered as plain: %+v", got)
	}
}

// P2-A15：去另一张图的传送：B 线事务（扣费与位置同一事务）提交后才交接，不再另调位置事务；客户端收到
// MapTransferNotice(TELEPORT)，落在路线的出生点。
func TestTeleportHandsOffAfterItsTransaction(t *testing.T) {
	r := travelHarness(t)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	var courier entity.ID
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) {
		for _, e := range sc.Entities().All() {
			if e.Kind == entity.NPC {
				courier = e.ID
			}
		}
	})
	r.send(&pb.Envelope{RequestId: "tp", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "tp",
		Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT,
		Body: &pb.AssetCommand_Teleport{Teleport: &pb.Teleport{DestinationId: "route_city_marsh", ExpectedPrice: 50,
			CurrencyId: "spirit_stone", NpcEntityId: uint64(courier)}}}}})
	r.settle(5)
	if r.mapOf(9) != cityMap {
		t.Fatal("moved before the transaction committed")
	}
	r.kernel.release()
	if !r.waitMap(9, marshMap, 400) {
		t.Fatalf("still on %s; errors %v", r.mapOf(9), errorCodes(r.dl.take("c-9")))
	}
	if e, _ := r.playerOn(marshMap, 9); e.Move.Pos() != marshArrival {
		t.Fatalf("landed at %v, want %v", e.Move.Pos(), marshArrival)
	}
	if calls := r.reloc.list(); len(calls) != 0 {
		t.Fatalf("a teleport ran its own position transaction: %+v", calls)
	}
	found := false
	for _, env := range r.dl.take("c-9") {
		if n := env.GetMapTransferNotice(); n != nil {
			found = n.GetReason() == pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT && n.GetTargetMapId() == string(marshMap)
		}
	}
	if !found {
		t.Fatal("no MapTransferNotice(TELEPORT)")
	}
}
