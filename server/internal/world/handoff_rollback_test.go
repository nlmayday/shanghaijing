package world

import (
	"strings"
	"sync/atomic"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-273③④ test helpers.

// onFirstRelocation runs fn on map m's loop (queued, not awaited) when the
// first relocation that is not a rollback commits; the handoff's next loop
// step runs after it.
func (r *handoffRig) onFirstRelocation(m port.MapID, fn func(zone.Tick, *scene.Scene)) {
	in := r.s.instances[m]
	fired := false
	r.reloc.hook = func(rl port.Relocation) {
		if fired || strings.HasSuffix(rl.RequestID, rollbackSuffix) {
			return
		}
		fired = true
		_ = in.z.Exec(func(t zone.Tick) { fn(t, in.sc) })
	}
}

// kill marks character c dead on sc (a test stand-in for a lethal hit).
func kill(sc *scene.Scene, c port.CharacterID) {
	if e, ok := sc.Entities().ByCharacter(c); ok {
		e.Alive, e.Life = false, entity.LifeRespawnable
	}
}

// expectRollback checks calls: the region exit's relocation, then its
// rollback derived from it.
func expectRollback(t *testing.T, calls []port.Relocation) {
	t.Helper()
	if len(calls) != 2 {
		t.Fatalf("position transactions %+v, want the relocation and its rollback", calls)
	}
	fwd, back := calls[0], calls[1]
	if back.RequestID != fwd.RequestID+rollbackSuffix || back.From != fwd.To || back.To != fwd.From ||
		back.Reason != fwd.Reason || back.Character != 9 || back.PortalID != "" ||
		back.PosXMM != int32(cityGate.X) || back.PosYMM != int32(cityGate.Y) {
		t.Fatalf("rollback %+v of %+v", back, fwd)
	}
	if !back.Compensation || fwd.Compensation {
		t.Fatalf("compensation marks: rollback %v, relocation %v", back.Compensation, fwd.Compensation)
	}
}

// expectStays checks that character 9 is back (or still) on test_city with
// the handoff ended.
func (r *handoffRig) expectStays(t *testing.T) {
	t.Helper()
	r.settle(10)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %q, want test_city", got)
	}
	e, ok := r.playerOn(cityMap, 9)
	if !ok || e.Handoff || e.HandoffCancelled || e.HandoffID != 0 {
		t.Fatalf("on test_city %v, handoff %v cancelled %v id %d", ok, e.Handoff, e.HandoffCancelled, e.HandoffID)
	}
	if _, ok := r.playerOn(marshMap, 9); ok {
		t.Fatal("also on test_marsh")
	}
}

// ISS-273③：位置事务提交后、离图前角色死亡：先提交反向位置事务（请求号由原请求号加固定后缀派生，内容由
// 交接请求决定），成功后角色留在源图。
func TestDeathAfterCommitRollsBackAndStays(t *testing.T) {
	r := handoffHarness(t)
	r.onFirstRelocation(cityMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.placeAt(cityMap, 9, cityGate)
	r.expectStays(t)
	expectRollback(t, r.reloc.list())
}

// ISS-273③：派生的回滚请求是确定的：同一交接再算一次得到同样的内容（重发时 B 线按幂等返回原结果，不会
// 因内容不同回 REQUEST_ID_REUSED）。工程收尾：回滚请求带补偿标记 Compensation（原因沿用原事务），供 B 线
// 收费钩子识别不扣费。
func TestRollbackRequestIsDeterministic(t *testing.T) {
	x := scene.ExitRequest{Character: 9, ID: 3, RequestID: "handoff:test_city:9:12", From: geom.Pt{X: 1, Y: 2},
		Exit: scene.Exit{ID: "p", Destination: marshMap}, Tick: 12}
	a, b := rollbackOf(x, cityMap, marshMap), rollbackOf(x, cityMap, marshMap)
	if a != b {
		t.Fatalf("%+v != %+v", a, b)
	}
	want := port.Relocation{Character: 9, RequestID: "handoff:test_city:9:12" + rollbackSuffix,
		Reason: pb.MapTransferReason_MAP_TRANSFER_REASON_REGION_EXIT, From: marshMap, To: cityMap, PosXMM: 1, PosYMM: 2,
		Compensation: true}
	if a != want {
		t.Fatalf("rollback %+v, want %+v", a, want)
	}
}

// ISS-273③：补偿失败：角色不进任何图（从源图移出、不存世界态，登录时以数据库位置为准），连接断开，可重新进入。
func TestRollbackFailureLeavesTheCharacterInNoMap(t *testing.T) {
	r := handoffHarness(t)
	r.onFirstRelocation(cityMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.reloc.failWhen = func(rl port.Relocation) error {
		if strings.HasSuffix(rl.RequestID, rollbackSuffix) {
			return port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "database down")
		}
		return nil
	}
	r.store.mu.Lock()
	saves := len(r.store.saves)
	r.store.mu.Unlock()
	r.placeAt(cityMap, 9, cityGate)
	for i := 0; i < 400 && r.mapOf(9) != ""; i++ {
		r.settle(1)
	}
	if got := r.mapOf(9); got != "" {
		t.Fatalf("on %q, want no map", got)
	}
	for _, m := range []port.MapID{cityMap, marshMap} {
		if _, ok := r.playerOn(m, 9); ok {
			t.Fatalf("still an entity on %s", m)
		}
	}
	if code, ok := r.dl.droppedCode("c-9"); !ok || code != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("disconnect %v %v, want UNAVAILABLE", ok, code)
	}
	r.store.mu.Lock()
	after := len(r.store.saves)
	r.store.mu.Unlock()
	if after != saves {
		t.Fatalf("%d world state saves after the failed rollback, want none", after-saves)
	}
	if _, err := r.join(9, "c-9b"); err != nil {
		t.Fatalf("cannot enter again: %v", err)
	}
}

// ISS-273③：加入目的图失败：先提交反向位置事务，成功后放回源图并告知原因。
func TestJoinFailureRollsBackAndRejoins(t *testing.T) {
	r := handoffHarness(t)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) { // a stray entity makes the join fail
		if _, err := sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Alive: true,
			Move: move.NewMover(marshArrival, 0, 0)}); err != nil {
			t.Error(err)
		}
	})
	r.placeAt(cityMap, 9, cityGate)
	r.settle(20)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %q, want back on test_city", got)
	}
	if e, ok := r.playerOn(cityMap, 9); !ok || e.Handoff {
		t.Fatalf("on test_city %v handoff %v", ok, e.Handoff)
	}
	expectRollback(t, r.reloc.list())
}

// ISS-273④：等待期间进入战斗或受伤取消交接；已提交的位置事务按③补偿，角色留在源图，收到 WORLD_IN_COMBAT。
func TestCombatWhileWaitingCancelsAndRollsBack(t *testing.T) {
	r := handoffHarness(t)
	r.onFirstRelocation(cityMap, func(_ zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(9)
		sc.Engaged(e, e)
	})
	r.placeAt(cityMap, 9, cityGate)
	r.expectStays(t)
	expectRollback(t, r.reloc.list())
	codes := errorCodes(r.dl.take("c-9"))
	if len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
		t.Fatalf("errors %v, want one WORLD_IN_COMBAT", codes)
	}
}

// ISS-273④：取消发生在位置事务之前：不提交位置事务，交接结束。
func TestCancelBeforeTheTransactionCommitsNothing(t *testing.T) {
	r := handoffHarness(t)
	_ = r.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "r-1",
		Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "r-1",
			Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"1"}}}}})
	r.step()
	r.placeAt(cityMap, 9, cityGate)
	r.settle(5)
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(9)
		sc.Engaged(e, e)
	})
	r.kernel.release()
	r.expectStays(t)
	if calls := r.reloc.list(); len(calls) != 0 {
		t.Fatalf("position transactions %+v after a cancel", calls)
	}
}

// grayName registers a stand-in state GRAY_NAME (its system is not built)
// whose check reads on; the fixture's city exit lists it.
func grayName(t *testing.T, on *atomic.Bool) *handoffRig {
	t.Helper()
	reg := scene.DefaultExitBlocks()
	if err := reg.Register(scene.ExitBlock{State: "GRAY_NAME", Code: pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED,
		Holds: func(*scene.Scene, *entity.Entity) bool { return on.Load() }}); err != nil {
		t.Fatal(err)
	}
	return handoffHarnessWith(t, Options{ExitBlocks: reg}, func(src fixtureSource) {
		src.extra[portalsTable] = withBlocked(src.extra[portalsTable], "p_city_marsh", "IN_COMBAT", "GRAY_NAME")
	})
}

// withBlocked copies rows with portal id's blocked_states set to states.
func withBlocked(rows []map[string]any, id string, states ...string) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		cp := map[string]any{}
		for k, v := range row {
			cp[k] = v
		}
		if cp["portal_id"] == id {
			list := make([]any, len(states))
			for j, s := range states {
				list[j] = s
			}
			cp["blocked_states"] = list
		}
		out[i] = cp
	}
	return out
}

// ISS-273①：系统登记的阻挡状态经注册表拦截走进出口，回它登记的错误码，不发起交接。
func TestRegisteredBlockedStateRefusesTheExit(t *testing.T) {
	var on atomic.Bool
	on.Store(true)
	r := grayName(t, &on)
	r.placeAt(cityMap, 9, cityGate)
	r.settle(20)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %s, want to stay", got)
	}
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("errors %v, want the registered code", codes)
	}
	if len(r.reloc.list()) != 0 {
		t.Fatal("position transaction although blocked")
	}
}

// ISS-273①：配置里出现未登记的阻挡状态名：装配失败（与 NPC 状态要求的未知值同样在启动时报错）。
func TestUnregisteredBlockedStateFailsAssembly(t *testing.T) {
	src, maps := handoffFixture(t)
	src.extra[portalsTable] = withBlocked(src.extra[portalsTable], "p_city_marsh", "IN_COMBAT", "GRAY_NAME")
	if _, err := Assemble(src, Options{Maps: maps}); err == nil || !strings.Contains(err.Error(), "GRAY_NAME") {
		t.Fatalf("assembled with an unregistered blocked state: %v", err)
	}
}

// ISS-273④：资产结果返回后、真正离图前在地图循环里重做预检：此时已处于阻挡状态则不离图，补偿已提交的位置
// 事务，告知该状态的错误码。
func TestPrecheckAgainBeforeLeaving(t *testing.T) {
	var on atomic.Bool
	r := grayName(t, &on)
	r.onFirstRelocation(cityMap, func(zone.Tick, *scene.Scene) { on.Store(true) })
	r.placeAt(cityMap, 9, cityGate)
	r.expectStays(t)
	expectRollback(t, r.reloc.list())
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("errors %v, want the registered code", codes)
	}
}

// ISS-274⑤：传送事务提交后、回调前角色死亡：世界提交一笔反向位置事务（请求号为传送的 request_id 加后缀，
// 目的图回到源图、落点为角色所在处），角色不移动。
func TestTeleportCommittedAfterDeathRollsBackThePosition(t *testing.T) {
	r := travelHarness(t)
	at := geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500}
	r.placeAt(cityMap, 9, at)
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
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.kernel.release()
	r.settle(20)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %q, want test_city", got)
	}
	calls := r.reloc.list()
	want := port.Relocation{Character: 9, RequestID: "tp" + rollbackSuffix, Reason: pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT,
		From: marshMap, To: cityMap, PosXMM: int32(at.X), PosYMM: int32(at.Y), Compensation: true}
	if len(calls) != 1 || calls[0] != want {
		t.Fatalf("position transactions %+v, want %+v", calls, want)
	}
	if e, _ := r.playerOn(cityMap, 9); e.Handoff || e.Move.Pos() != at {
		t.Fatalf("handoff %v at %v", e.Handoff, e.Move.Pos())
	}
}
