package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-B13 world side: the quest log is read outside the loop and applied
// by version (QuestsLoaded → QuestTrackerUpdate); committed quest
// commands, kill settlements and pickups a character's objectives wait
// for ask for a new log; the NPC menu lists the NPC's quests.

var questGiverAt = geom.Pt{X: 26_000, Y: 25_000}

type questRig struct {
	*gearRig
	reloads []port.CharacterID
	npcID   entity.ID
}

func newQuestRig(t *testing.T, tweaks ...func(*scene.Config)) *questRig {
	t.Helper()
	q := &questRig{gearRig: &gearRig{t: t, fr: &frames{}, k: &useKernel{}}}
	r := q.gearRig
	gate, err := assets.New(assets.Config{Kernel: r.k, Downlink: r.fr})
	if err != nil {
		t.Fatal(err)
	}
	r.gate = gate
	stands := []npc.Stand{{NPC: "npc_lu", Visual: "CHR_LU", Pos: questGiverAt, Services: []npc.Service{
		{ID: "svc_lu_quest", Type: npc.Quest, Distance: 5000, Requires: []npc.Requirement{npc.Alive}}}}}
	cfg := scene.Config{MapID: "w01", Downlink: r.fr, Assets: gate, NPCs: stands,
		Session: &session.Rules{PVE: 5000, PVP: 10_000},
		Quests:  &scene.QuestConfig{Reload: func(c port.CharacterID) { q.reloads = append(q.reloads, c) }}}
	for _, tw := range tweaks {
		tw(&cfg)
	}
	r.sc = newScene(t, flat{}, cfg)
	for _, e := range r.sc.Entities().All() {
		if e.Kind == entity.NPC {
			q.npcID = e.ID
		}
	}
	r.pl, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(geom.Pt{X: 24_000, Y: 25_000}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	gate.Track(9, "c9")
	r.tick()
	r.fr.take()
	return q
}

func track(id string, current int64) *pb.QuestTrack {
	return &pb.QuestTrack{QuestId: id, State: pb.QuestState_QUEST_STATE_ACTIVE, TitleKey: "loc." + id, Tracked: true,
		Objectives: []*pb.QuestObjective{{ObjectiveId: id + "_o", Current: current, Required: 3}}}
}

func trackerUpdates(envs []*pb.Envelope) []*pb.QuestTrackerUpdate {
	return worldEvents(envs, (*pb.WorldEvent).GetQuestTrackerUpdate, func(m *pb.QuestTrackerUpdate) bool { return m == nil })
}

func ids(ts []*pb.QuestTrack) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.GetQuestId())
	}
	return out
}

// A newer log pushes only what changed (upserts by quest_id, removals);
// the same or an older version pushes nothing.
func TestQuestLogVersionsAndTrackerDiff(t *testing.T) {
	q := newQuestRig(t)
	q.sc.QuestsLoaded(q.now(), 9, port.QuestLog{Version: 2, Tracks: []*pb.QuestTrack{track("a", 0)}}, nil)
	ups := trackerUpdates(q.tick())
	if len(ups) != 1 || len(ups[0].GetUpserts()) != 1 || ups[0].GetUpserts()[0].GetQuestId() != "a" {
		t.Fatalf("first log updates %v", ups)
	}
	for _, v := range []int64{2, 1} {
		q.sc.QuestsLoaded(q.now(), 9, port.QuestLog{Version: v}, nil)
		if ups := trackerUpdates(q.tick()); len(ups) != 0 {
			t.Fatalf("version %d pushed %v", v, ups)
		}
	}
	q.sc.QuestsLoaded(q.now(), 9, port.QuestLog{Version: 3, Tracks: []*pb.QuestTrack{track("a", 1), track("b", 0)}}, nil)
	ups = trackerUpdates(q.tick())
	if len(ups) != 1 || len(ups[0].GetUpserts()) != 2 || len(ups[0].GetRemovedQuestIds()) != 0 {
		t.Fatalf("changed log updates %v", ups)
	}
	q.sc.QuestsLoaded(q.now(), 9, port.QuestLog{Version: 4, Tracks: []*pb.QuestTrack{track("b", 0)}}, nil)
	ups = trackerUpdates(q.tick())
	if len(ups) != 1 || len(ups[0].GetUpserts()) != 0 || len(ups[0].GetRemovedQuestIds()) != 1 ||
		ups[0].GetRemovedQuestIds()[0] != "a" {
		t.Fatalf("removal updates %v", ups)
	}
	if got := ids(q.pl.Skills.Quests.Tracks); len(got) != 1 || got[0] != "b" {
		t.Fatalf("held log %v", got)
	}
}

func questEnv(req string, op pb.AssetOperation, npcEntity entity.ID) *pb.Envelope {
	ac := &pb.AssetCommand{RequestId: req, Operation: op}
	switch op {
	case pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT:
		ac.Body = &pb.AssetCommand_QuestAccept{QuestAccept: &pb.QuestAccept{QuestId: "a", NpcEntityId: uint64(npcEntity)}}
	case pb.AssetOperation_ASSET_OPERATION_QUEST_ABANDON:
		ac.Body = &pb.AssetCommand_QuestAbandon{QuestAbandon: &pb.QuestAbandon{QuestId: "a"}}
	default:
		ac.Body = &pb.AssetCommand_DialogueChoose{DialogueChoose: &pb.DialogueChoose{NpcEntityId: uint64(npcEntity),
			DialogueId: "d", OptionId: "go"}}
	}
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}
}

// A committed accept, abandon or dialogue choice asks for the log; a
// refused one does not.
func TestCommittedQuestCommandsReloadTheLog(t *testing.T) {
	q := newQuestRig(t)
	ops := []pb.AssetOperation{pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT,
		pb.AssetOperation_ASSET_OPERATION_QUEST_ABANDON, pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE, pb.AssetOperation_ASSET_OPERATION_QUEST_PIN_SET}
	for i, op := range ops {
		q.tick(questEnv("r"+op.String(), op, q.npcID))
		req, done := q.k.last()
		if req.Refused != 0 {
			t.Fatalf("%s refused by the world: %s", op, req.Refused)
		}
		done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req.RequestID, Operation: op,
			Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(q.at())}})
		q.tick()
		if len(q.reloads) != i+1 || q.reloads[i] != 9 {
			t.Fatalf("after %s reloads %v", op, q.reloads)
		}
	}
	q.tick(questEnv("rx", pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, q.npcID))
	req, done := q.k.last()
	done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req.RequestID, Operation: req.Command.GetOperation(),
		Result: pb.AssetResult_ASSET_RESULT_REJECTED, ErrorCode: pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE}})
	q.tick()
	if len(q.reloads) != len(ops) {
		t.Fatalf("a refused accept reloaded: %v", q.reloads)
	}
}

// The NPC menu lists that NPC's offers from the held log only.
func TestNPCMenuListsItsQuests(t *testing.T) {
	q := newQuestRig(t)
	mine := &pb.NpcQuestEntry{QuestId: "mq", State: pb.QuestState_QUEST_STATE_AVAILABLE, TitleKey: "loc.mq",
		Dialogue: &pb.DialogueView{DialogueId: "dlg_1"}}
	q.sc.QuestsLoaded(q.now(), 9, port.QuestLog{Version: 1, Offers: []port.QuestOffer{{NPC: "npc_lu", Entry: mine},
		{NPC: "npc_other", Entry: &pb.NpcQuestEntry{QuestId: "sq"}}}}, nil)
	env := &pb.Envelope{RequestId: "open-1", Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{
		NpcEntityId: uint64(q.npcID)}}}
	var menu *pb.NpcServiceMenu
	for _, f := range q.tick(env) {
		if m := f.GetNpcServiceMenu(); m != nil {
			menu = m
		}
	}
	if menu == nil || len(menu.GetQuests()) != 1 || menu.GetQuests()[0].GetQuestId() != "mq" ||
		menu.GetQuests()[0].GetDialogue().GetDialogueId() != "dlg_1" {
		t.Fatalf("menu %v", menu)
	}
}

func withQuests(reloads *[]port.CharacterID) func(*scene.Config) {
	return func(c *scene.Config) {
		c.Quests = &scene.QuestConfig{Reload: func(ch port.CharacterID) { *reloads = append(*reloads, ch) }}
	}
}

// A committed kill asks for the log of the eligible characters here whose
// objectives wait for that monster; nobody else's.
func TestKillReloadsOnlyWatchers(t *testing.T) {
	for _, watching := range []bool{true, false} {
		var reloads []port.CharacterID
		g := newGroundRig(t, withQuests(&reloads))
		if watching {
			g.pl.Skills.Quests = port.QuestLog{Version: 1, Watches: []port.QuestWatch{{Kind: port.QuestKill, Ref: "m101"}}}
		}
		g.pl.Skills.QuestsLoaded = true
		g.killDummy(t)
		p := g.plans[0]
		g.sc.KillSettled(zone.Tick{Seq: g.n + 1, At: g.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
		want := 0
		if watching {
			want = 1
		}
		if len(reloads) != want || (watching && reloads[0] != 9) {
			t.Fatalf("watching %v: reloads %v", watching, reloads)
		}
	}
}

// A committed pickup of an item a collect objective waits for asks for
// the log; a refused one does not.
func TestPickupReloadsCollectors(t *testing.T) {
	var reloads []port.CharacterID
	g := newGroundRig(t, withQuests(&reloads))
	g.pl.Skills.Quests = port.QuestLog{Version: 1,
		Watches: []port.QuestWatch{{Kind: port.QuestCollect, Ref: "eq_lq_wpn_qm"}}}
	g.pl.Skills.QuestsLoaded = true
	g.restore(g.record(11), g.record(12))
	g.tickAs(9, "c9", pickupEnv("r1", "11"))
	res := pickupResult("r1", "11", pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	g.sc.PickupDone(zone.Tick{Seq: g.n + 1, At: g.at()}, g.pickups[0], []scene.PickupOutcome{{DropID: 11, Result: res}})
	g.tick()
	if len(reloads) != 0 {
		t.Fatalf("refused pickup reloaded %v", reloads)
	}
	g.tickAs(9, "c9", pickupEnv("r2", "12"))
	res = pickupResult("r2", "12", pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	res.Grants = []*pb.RewardGrant{{RefId: "eq_lq_wpn_qm", Amount: 1}}
	g.sc.PickupDone(zone.Tick{Seq: g.n + 1, At: g.at()}, g.pickups[len(g.pickups)-1],
		[]scene.PickupOutcome{{DropID: 12, Result: res}})
	if len(reloads) != 1 || reloads[0] != 9 {
		t.Fatalf("pickup reloads %v", reloads)
	}
}
