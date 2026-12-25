package world

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Chapter-1 quest NPCs on the formal configuration (2026-12-26): the
// submit NPC of MQ102 (npc_wl_02) offers a QUEST service, so a player
// within its 3 m passes the NPC precheck of QuestSubmit, and opening its
// menu from 16 m answers WORLD_NPC_OUT_OF_RANGE (a service-less NPC opened
// from any distance and then refused the submit as out of reach).

func formalNPCHarness(t *testing.T, log port.QuestLog) (*harness, *kernelCalls) {
	t.Helper()
	rt := formalRuntime(t, Options{})
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	k := &kernelCalls{}
	var err error
	if h.s, err = NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: rt, Assets: k,
		Quests: &fakeQuests{log: log}}); err != nil {
		t.Fatal(err)
	}
	return h, k
}

// placeNear finds npcID's entity and teleports character c dx millimetres
// east of it (west when the east side is blocked).
func (h *harness) placeNear(c port.CharacterID, npcID string, dx int64) entity.ID {
	h.t.Helper()
	var id entity.ID
	h.onLoop(c, func(t zone.Tick) {
		sc := h.s.instances[h.rt.spawnMap].sc
		var at geom.Pt
		for _, e := range sc.Entities().All() {
			if e.Kind == entity.NPC && e.Profile.NPCID == npcID {
				id, at = e.ID, e.Move.Pos()
			}
		}
		pl, ok := sc.Entities().ByCharacter(c)
		if id == 0 || !ok {
			return
		}
		if sc.Teleport(t, pl, geom.Pt{X: at.X + dx, Y: at.Y}) != 0 && sc.Teleport(t, pl, geom.Pt{X: at.X - dx, Y: at.Y}) != 0 {
			h.t.Errorf("no standable point %d mm from %s", dx, npcID)
		}
	})
	if id == 0 {
		h.t.Fatalf("NPC %s not on the map", npcID)
	}
	h.steps(2)
	return id
}

func TestMQ102SubmitNPCPassesThePrecheckWithinReach(t *testing.T) {
	log := port.QuestLog{Version: 1, Tracks: []*pb.QuestTrack{{QuestId: "mq102", State: pb.QuestState_QUEST_STATE_COMPLETABLE}},
		Offers: []port.QuestOffer{{NPC: "npc_wl_02", Entry: &pb.NpcQuestEntry{QuestId: "mq102",
			State: pb.QuestState_QUEST_STATE_COMPLETABLE}}}}
	h, k := formalNPCHarness(t, log)
	if _, err := h.join(9, "c-9"); err != nil {
		t.Fatal(err)
	}
	h.steps(4)
	npcEnt := h.placeNear(9, "npc_wl_02", 16_000)
	h.dl.take("c-9")
	open := func(req string) *pb.Envelope {
		if err := h.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: req,
			Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: uint64(npcEnt)}}}}); err != nil {
			t.Fatal(err)
		}
		h.steps(2)
		for _, f := range h.dl.take("c-9") {
			if f.GetRequestId() == req {
				return f
			}
		}
		t.Fatalf("no answer to %s", req)
		return nil
	}
	if f := open("far"); f.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		t.Fatalf("menu from 16 m: %v", f)
	}

	h.placeNear(9, "npc_wl_02", 2_000)
	if f := open("near"); f.GetNpcServiceMenu().GetNpcId() != "npc_wl_02" {
		t.Fatalf("menu from 2 m: %v", f)
	}
	err := h.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "sub",
		Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "sub",
			Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT,
			Body: &pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{QuestId: "mq102",
				NpcEntityId: uint64(npcEnt)}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	h.steps(2)
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.subs) != 1 || k.subs[0].Refused != 0 || k.subs[0].NPC != "npc_wl_02" {
		t.Fatalf("kernel got %+v", k.subs)
	}
}
