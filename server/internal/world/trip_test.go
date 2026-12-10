package world

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-280④、P2-B12 他方请求③：世界回滚已提交的传送（:rollback 补偿位置事务提交成功）后发一条
// transport.trip.completed：route_id 为原路线，from_map/to_map 为补偿的源图与目的图，fee = 0，risk_id 取原
// 路线，request_id 为补偿请求号，compensated = true。正向传送的那条由 B 线资产命令提交后发，世界不重复。

// sendTeleport submits character 9's teleport tp to test_marsh at the courier.
func (r *travelRig) sendTeleport() {
	r.send(&pb.Envelope{RequestId: "tp", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "tp",
		Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT,
		Body: &pb.AssetCommand_Teleport{Teleport: &pb.Teleport{DestinationId: "route_city_marsh", ExpectedPrice: 50,
			CurrencyId: "spirit_stone", NpcEntityId: uint64(r.courier())}}}}})
	r.settle(5)
}

func TestCompensatedTeleportEmitsTrip(t *testing.T) {
	r := travelHarness(t)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	r.sendTeleport()
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.kernel.release()
	r.settle(20)
	got := r.ev.named(eventTripCompleted)
	if len(got) != 1 {
		t.Fatalf("trip events %+v, want one", got)
	}
	ev := got[0]
	if ev.Character != 9 || ev.RequestID != "tp"+rollbackSuffix || ev.OccurredUnixMs <= 0 ||
		field(ev, "route_id").Str != "route_city_marsh" || field(ev, "from_map").Str != string(marshMap) ||
		field(ev, "to_map").Str != string(cityMap) || field(ev, "fee").Int != 0 || field(ev, "risk_id").Str != "field" ||
		field(ev, "request_id").Str != "tp"+rollbackSuffix || !field(ev, "compensated").Bool {
		t.Fatalf("trip event %+v", ev)
	}
}

// 正常传送：世界不发（B 线发）；区域出口的回滚也不发。
func TestTripOnlyForACompensatedTeleport(t *testing.T) {
	r := travelHarness(t)
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	r.sendTeleport()
	r.kernel.release()
	if !r.waitMap(9, marshMap, 400) {
		t.Fatalf("still on %s", r.mapOf(9))
	}
	if got := r.ev.named(eventTripCompleted); len(got) != 0 {
		t.Fatalf("world emitted a trip for a plain teleport: %+v", got)
	}

	h := handoffHarness(t)
	h.onFirstRelocation(cityMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	h.placeAt(cityMap, 9, cityGate)
	h.expectStays(t)
	if got := h.ev.named(eventTripCompleted); len(got) != 0 {
		t.Fatalf("trip for a region exit rollback: %+v", got)
	}
}
