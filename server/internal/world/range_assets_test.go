package world

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// TR-32 (test-range.md §3, P1-D16): nothing produced in a test range
// leaves it. The range scene is built without the asset gateway, the kill
// settlement book, ground drops, the talisman refund and the quest record
// (runtime.go buildScene, range.go rangeOutputs), so no asset command of a
// range ever reaches the asset kernel. These tests prove it end to end on
// a world whose every asset port is wired, as the game server wires it:
// the same actions on an open map reach those ports (the control), in a
// range none of them does.

// assetPorts are recording fakes of every world port that creates,
// moves or destroys an asset fact.
type assetPorts struct {
	kernel  *kernelCalls
	kills   *fakeKills
	ground  *fakeGround
	refunds *fakeRefunds
	quests  *fakeQuests
}

func newAssetPorts() *assetPorts {
	return &assetPorts{kernel: &kernelCalls{},
		kills: &fakeKills{answer: func(int) (lootplan.SettleResult, error) { return lootplan.SettleResult{}, nil },
			sent: make(chan struct{}, 1)},
		ground: &fakeGround{pick: func(int, lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
			return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS}, nil
		}},
		refunds: &fakeRefunds{}, quests: &fakeQuests{}}
}

// assetCounts is what reached the asset ports so far.
type assetCounts struct{ subs, views, kills, picks, expires, refunds, quests int }

func (a *assetPorts) counts() assetCounts {
	var c assetCounts
	c.subs, c.views = a.kernel.counts()
	c.kills = a.kills.count()
	a.ground.mu.Lock()
	c.picks, c.expires = len(a.ground.picks), len(a.ground.expires)
	a.ground.mu.Unlock()
	c.refunds = len(a.refunds.list())
	_, recs := a.quests.state()
	c.quests = len(recs)
	return c
}

// newRangeAssetHarness is newRangeHarness on a world with every asset
// port wired: character 701 in w01 at w01P0.
func newRangeAssetHarness(t *testing.T) (*harness, *assetPorts) {
	t.Helper()
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{},
		rt: formalRuntime(t, Options{DebugUnlock: true, RangeIdle: rangeIdle})}
	a := newAssetPorts()
	s, err := NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: h.rt,
		Assets: a.kernel, Kills: a.kills, LootIDs: id.NewSequence(1), Ground: a.ground, Refunds: a.refunds, Quests: a.quests})
	if err != nil {
		t.Fatal(err)
	}
	h.s = s
	if _, err := h.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.teleport(gmA, char, "", w01P0); err != nil {
		t.Fatal(err)
	}
	return h, a
}

// killOn spawns an m101 next to inst's at and kills it with the character's
// basic skill through the damage pipeline.
func killOn(h *harness, inst string, at *pb.Vec2, seq uint32) {
	h.t.Helper()
	mob, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: inst, TemplateId: "m101", Count: 1,
			Position: &pb.Vec2{XMm: at.GetXMm() + 1000, YMm: at.GetYMm()}})
	})
	if err != nil || len(mob.GetEntityIds()) != 1 {
		h.t.Fatalf("spawn on %s: %v %v", inst, mob, err)
	}
	mid := mob.GetEntityIds()[0]
	h.onInstance(inst, func(_ zone.Tick, sc *scene.Scene) {
		m, _ := sc.Entities().Get(entity.ID(mid))
		m.Combat.HP = 1
	})
	env := &pb.Envelope{RequestId: "kill", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: seq, SkillId: "qmj_a0", TargetEntityId: mid, Facing: &pb.Direction{}}}}
	if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
		h.t.Fatal(err)
	}
	h.steps(40)
	h.onInstance(inst, func(_ zone.Tick, sc *scene.Scene) {
		if _, ok := sc.Entities().Get(entity.ID(mid)); ok {
			h.t.Fatalf("m101 on %s not killed", inst)
		}
	})
}

// rangeAssetCommands are the asset commands a player can send: bag moves,
// use, equip, stack merge and split, shop buy and sell, discard,
// warehouse, quest submit, pickup of pending claims.
var rangeAssetCommands = []pb.AssetOperation{
	pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, pb.AssetOperation_ASSET_OPERATION_ITEM_USE,
	pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, pb.AssetOperation_ASSET_OPERATION_STACK_MERGE,
	pb.AssetOperation_ASSET_OPERATION_STACK_SPLIT, pb.AssetOperation_ASSET_OPERATION_SHOP_BUY,
	pb.AssetOperation_ASSET_OPERATION_SHOP_SELL, pb.AssetOperation_ASSET_OPERATION_SHOP_BUYBACK,
	pb.AssetOperation_ASSET_OPERATION_ITEM_DISCARD, pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_DEPOSIT,
	pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, pb.AssetOperation_ASSET_OPERATION_PENDING_CLAIM_TAKE,
}

// sendAssets delivers every rangeAssetCommands entry, a pickup request and
// an asset view request from the character, then steps the loops.
func sendAssets(h *harness, tag string) {
	h.t.Helper()
	for i, op := range rangeAssetCommands {
		rid := tag + "-" + op.String()
		env := &pb.Envelope{RequestId: rid, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{
			RequestId: rid, Operation: op, TargetIds: []string{"1"}}}}
		if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
			h.t.Fatalf("command %d: %v", i, err)
		}
	}
	for _, env := range []*pb.Envelope{
		{RequestId: tag + "-pick", Payload: &pb.Envelope_PickupRequest{PickupRequest: &pb.PickupRequest{DropIds: []string{"d1"}}}},
		{RequestId: tag + "-view", Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{}}},
	} {
		if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
			h.t.Fatal(err)
		}
	}
	h.steps(5)
}

// replyCodes are the ErrorReply codes sent to conn by request ID.
func replyCodes(h *harness, conn port.ConnID) map[string]pb.ErrorCode {
	out := map[string]pb.ErrorCode{}
	for _, f := range h.dl.take(conn) {
		if e := f.GetError(); e != nil {
			out[f.GetRequestId()] = e.GetCode()
		}
	}
	return out
}

// TR-32: a character in a range kills a monster that drops on open maps,
// sends every asset command, a pickup and a view request, has its assets
// refreshed, dies and stands up again, and leaves. None of it reaches the
// asset kernel, the kill settlement, the ground drops, the talisman refund
// or the quest record; every asset command is answered (not dropped)
// NOT_IMPLEMENTED. Back on the open map the same actions do reach them.
func TestRangeReachesNoAssetPort(t *testing.T) {
	h, a := newRangeAssetHarness(t)
	ra := h.mustRange(gmA)
	if _, err := h.teleport(gmA, char, ra, inRng); err != nil {
		t.Fatal(err)
	}
	h.steps(5)
	h.dl.take("c1")
	before := a.counts()

	killOn(h, ra, inRng, 1)
	sendAssets(h, "rng")
	codes := replyCodes(h, "c1")
	for _, op := range rangeAssetCommands {
		if c := codes["rng-"+op.String()]; c != pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED {
			t.Errorf("%s in the range answered %s, want NOT_IMPLEMENTED", op, c)
		}
	}
	if c := codes["rng-pick"]; c != pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED {
		t.Errorf("pickup in the range answered %s", c)
	}
	if err := h.s.RefreshAssets(char, nil); err != nil {
		t.Fatal(err)
	}
	h.onInstance(ra, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(char)
		e.Combat.HP = 0
		lethal(sc, e.ID, e.ID, tk)
	})
	h.steps(200)
	h.dl.take("c1")
	if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: &pb.Envelope{RequestId: "up",
		Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{}}}}); err != nil {
		t.Fatal(err)
	}
	h.steps(5)
	if c, ok := replyCodes(h, "c1")["up"]; ok {
		t.Fatalf("respawn in the range refused %s", c)
	}
	if got := a.counts(); got != before {
		t.Fatalf("asset ports reached from the range: before %+v, after %+v", before, got)
	}

	// Leaving: back on w01 the character only reads its view; nothing is
	// written for what happened in the range.
	if _, err := h.teleport(gmA, char, "w01#1", w01P1); err != nil {
		t.Fatal(err)
	}
	h.steps(5)
	left := a.counts()
	if left.subs != before.subs || left.kills != before.kills || left.picks != before.picks ||
		left.refunds != before.refunds || left.quests != before.quests {
		t.Fatalf("leaving the range wrote assets: before %+v, after %+v", before, left)
	}

	// Control: the same kill and commands on the open map reach the ports.
	h.dl.take("c1")
	killOn(h, "w01#1", w01P1, 2)
	sendAssets(h, "w01")
	h.steps(20)
	// The loop hands the plan to its own goroutine (service.go settleKill):
	// wait for it to reach the settler instead of hoping it was scheduled.
	a.kills.awaitPlans(t, left.kills+1)
	open := a.counts()
	if open.kills <= left.kills {
		t.Errorf("open-map kill reached no kill settlement: %+v", open)
	}
	if open.subs-left.subs != len(rangeAssetCommands) || open.views <= left.views {
		t.Errorf("open-map asset commands: %d of %d reached the kernel, views %d → %d",
			open.subs-left.subs, len(rangeAssetCommands), left.views, open.views)
	}
}
