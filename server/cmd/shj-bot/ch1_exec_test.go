package main

import (
	"io"
	"log/slog"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// sent drains the offline connection's outbox.
func sent(s *session) []*pb.Envelope {
	var out []*pb.Envelope
	for {
		select {
		case o := <-s.c.out:
			out = append(out, o.env)
		default:
			return out
		}
	}
}

// offlineCh1 is a chapter bot on the offline connection, standing at
// npc_a (entity 77) with the test chain.
func offlineCh1(t *testing.T) (*ch1Bot, *session) {
	t.Helper()
	s := offlineSession()
	c := newCh1State()
	s.onFrame = c.apply
	s.handle(frame(1, &pb.Envelope{Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: &pb.WorldSnapshot{
		Self: &pb.SelfState{EntityId: 5, RealmNode: 1, LifeState: pb.LifeState_LIFE_STATE_ALIVE, Position: &pb.Vec2{XMm: 1000, YMm: 2500}},
		Visible: []*pb.EntityAppearance{{Ref: &pb.EntityRef{EntityId: 77, Kind: pb.EntityKind_ENTITY_KIND_NPC}, NpcId: "npc_a",
			Move: &pb.EntityMove{Position: &pb.Vec2{XMm: 1000, YMm: 2000}}}}}}}))
	sent(s) // the snapshot's ResumeAck
	d := testCh1Data()
	d.talkReachMm = 2000
	now := time.Unix(2000, 0)
	b := newCh1Bot(&env{}, d, s, c, newCh1Recorder(now), slog.New(slog.NewTextHandler(io.Discard, nil)), now)
	return b, s
}

// Accept, dialogue choice and hand-in all go through the NPC menu: open it
// within service distance, answer it with the command the menu allows,
// and count the hand-in once the server confirms it.
func TestCh1BotTalksThroughTheMenu(t *testing.T) {
	b, s := offlineCh1(t)
	now := time.Unix(2001, 0)
	b.think(now)
	out := sent(s)
	if len(out) != 1 || out[0].GetNpcServiceOpen().GetNpcEntityId() != 77 {
		t.Fatalf("want one NpcServiceOpen for entity 77, got %v", out)
	}
	s.handle(frame(2, &pb.Envelope{Payload: &pb.Envelope_NpcServiceMenu{NpcServiceMenu: menu(
		&pb.NpcQuestEntry{QuestId: "qa", State: pb.QuestState_QUEST_STATE_AVAILABLE, RequiredNode: 1})}}))
	b.think(now.Add(thinkEvery))
	out = sent(s)
	if len(out) != 1 || out[0].GetAssetCommand().GetQuestAccept().GetQuestId() != "qa" {
		t.Fatalf("want QuestAccept qa, got %v", out)
	}
	rid := out[0].GetRequestId()
	s.handle(frame(3, &pb.Envelope{RequestId: rid, Payload: &pb.Envelope_AssetCommandResult{AssetCommandResult: &pb.AssetCommandResult{
		RequestId: rid, Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}}))
	s.handle(frame(4, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_QuestTrackerUpdate{QuestTrackerUpdate: &pb.QuestTrackerUpdate{
		Upserts: []*pb.QuestTrack{{QuestId: "qa", State: pb.QuestState_QUEST_STATE_COMPLETABLE, SubmitNpcId: "npc_a"}}}}})))
	b.think(now.Add(3 * time.Second))
	if b.step.kind != stepTalk || b.step.quest != "qa" || b.rec.cur.Name != "qa" {
		t.Fatalf("step %v phase %s", b.step, b.rec.cur.Name)
	}
	out = sent(s)
	if len(out) != 1 || out[0].GetNpcServiceOpen() == nil {
		t.Fatalf("want a menu open for the hand-in, got %v", out)
	}
	s.handle(frame(5, &pb.Envelope{Payload: &pb.Envelope_NpcServiceMenu{NpcServiceMenu: menu(
		&pb.NpcQuestEntry{QuestId: "qa", State: pb.QuestState_QUEST_STATE_COMPLETABLE})}}))
	b.think(now.Add(3*time.Second + thinkEvery))
	out = sent(s)
	if len(out) != 1 || out[0].GetAssetCommand().GetQuestSubmit().GetQuestId() != "qa" {
		t.Fatalf("want QuestSubmit qa, got %v", out)
	}
	rid = out[0].GetRequestId()
	s.handle(frame(6, &pb.Envelope{RequestId: rid, Payload: &pb.Envelope_AssetCommandResult{AssetCommandResult: &pb.AssetCommandResult{
		RequestId: rid, Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}}))
	b.think(now.Add(4 * time.Second))
	if !b.done["qa"] {
		t.Fatal("the confirmed hand-in must mark qa done")
	}
	if _, ok := b.rec.submits["qa"]; !ok {
		t.Fatal("the recorder must note the hand-in")
	}
}

// Between fights a hurt bot rests for the out-of-combat regeneration and
// resumes once healed.
func TestCh1BotRestsWhenHurt(t *testing.T) {
	b, _ := offlineCh1(t)
	b.c.hpMax = 1000
	b.s.st.hp = 300
	now := time.Unix(2001, 0)
	if !b.rest(now) {
		t.Fatal("30% HP between fights must rest")
	}
	b.s.st.hp = 600
	if !b.rest(now) {
		t.Fatal("keeps resting until healed")
	}
	b.s.st.hp = 950
	if b.rest(now) {
		t.Fatal("healed: fight again")
	}
}

// The tutorial weapon lies on the ground as the bot's own drop: the equip
// step picks it up first (ISS-331), then equips it from the bag.
func TestCh1BotPicksUpOwnDropBeforeEquipping(t *testing.T) {
	b, s := offlineCh1(t)
	b.c.tutorial = forcedStep("t_equip")
	s.handle(frame(2, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_GroundDropUpsert{GroundDropUpsert: &pb.GroundDrop{
		DropId: "d1", TemplateId: "wpn", OwnedByYou: true, Position: &pb.Vec2{XMm: 1000, YMm: 2500}}}})))
	b.think(time.Unix(2001, 0))
	out := sent(s)
	if len(out) != 1 || len(out[0].GetPickupRequest().GetDropIds()) != 1 || out[0].GetPickupRequest().GetDropIds()[0] != "d1" {
		t.Fatalf("want PickupRequest d1, got %v", out)
	}
}

// A refused command is kept as the last error with its code (what the
// stall report prints).
func TestCh1BotRecordsRefusals(t *testing.T) {
	b, s := offlineCh1(t)
	now := time.Unix(2001, 0)
	b.think(now)
	sent(s)
	s.handle(frame(2, &pb.Envelope{Payload: &pb.Envelope_NpcServiceMenu{NpcServiceMenu: menu(
		&pb.NpcQuestEntry{QuestId: "qa", State: pb.QuestState_QUEST_STATE_AVAILABLE})}}))
	b.think(now.Add(thinkEvery))
	rid := sent(s)[0].GetRequestId()
	s.handle(frame(3, &pb.Envelope{RequestId: rid, Payload: &pb.Envelope_AssetCommandResult{AssetCommandResult: &pb.AssetCommandResult{
		RequestId: rid, Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_QUEST_NODE_INSUFFICIENT}}}))
	b.think(now.Add(2 * thinkEvery))
	if want := "ASSET_OPERATION_QUEST_ACCEPT QUEST_NODE_INSUFFICIENT qa"; b.lastErr != want {
		t.Fatalf("last error %q, want %q", b.lastErr, want)
	}
	st := b.stall(now, "x")
	if st.PosMm != [2]int64{1000, 2500} {
		t.Fatalf("stall position %v", st.PosMm)
	}
}
