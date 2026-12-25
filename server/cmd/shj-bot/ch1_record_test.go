package main

import (
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func tickWith(events ...*pb.WorldEvent) *pb.Envelope {
	return &pb.Envelope{Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{Events: events}}}
}

// The chapter state follows the server's own updates: tracker upserts and
// removals, tutorial steps, cultivation, node, and the bot's kills by
// monster template.
func TestCh1StateAppliesServerUpdates(t *testing.T) {
	s := offlineSession()
	c := newCh1State()
	s.onFrame = c.apply
	s.handle(frame(1, &pb.Envelope{Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: &pb.WorldSnapshot{
		Self: &pb.SelfState{EntityId: 5, RealmNode: 1, LifeState: pb.LifeState_LIFE_STATE_ALIVE,
			Cultivation: &pb.CultivationState{RealmNode: 1, Cultivation: 10},
			Tutorial:    &pb.TutorialStepUpdate{FlowId: "f", Step: forcedStep("t_move")},
			Quests:      []*pb.QuestTrack{{QuestId: "qa", State: pb.QuestState_QUEST_STATE_ACTIVE}}},
		Visible: []*pb.EntityAppearance{
			{Ref: &pb.EntityRef{EntityId: 9, Kind: pb.EntityKind_ENTITY_KIND_MONSTER}, TemplateId: "m9", Move: &pb.EntityMove{Position: &pb.Vec2{}}, LifeState: pb.LifeState_LIFE_STATE_ALIVE},
			{Ref: &pb.EntityRef{EntityId: 3, Kind: pb.EntityKind_ENTITY_KIND_NPC}, NpcId: "npc_a", Move: &pb.EntityMove{Position: &pb.Vec2{}}},
		}}}}))
	if c.node != 1 || c.tutorial.GetStepId() != "t_move" || len(c.questList()) != 1 || c.npcEntity["npc_a"] != 3 {
		t.Fatalf("after snapshot: %+v", c)
	}
	s.handle(frame(2, tickWith(
		&pb.WorldEvent{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{EntityId: 9, KillerEntityId: 5}}},
		&pb.WorldEvent{Event: &pb.WorldEvent_CultivationChanged{CultivationChanged: &pb.CultivationChanged{Delta: 30,
			SourceClass: pb.SourceClass_SOURCE_CLASS_NATURAL, State: &pb.CultivationState{RealmNode: 1, Cultivation: 40}}}},
		&pb.WorldEvent{Event: &pb.WorldEvent_QuestTrackerUpdate{QuestTrackerUpdate: &pb.QuestTrackerUpdate{RemovedQuestIds: []string{"qa"}}}},
		&pb.WorldEvent{Event: &pb.WorldEvent_TutorialStepUpdate{TutorialStepUpdate: &pb.TutorialStepUpdate{FlowId: "f"}}},
		&pb.WorldEvent{Event: &pb.WorldEvent_RealmNodeChanged{RealmNodeChanged: &pb.RealmNodeChanged{FromNode: 1, ToNode: 2}}},
	)))
	if c.tutorial != nil || len(c.questList()) != 0 || c.node != 2 {
		t.Fatalf("after tick: tutorial %v quests %v node %d", c.tutorial, c.questList(), c.node)
	}
	if len(c.events) != 2 || c.events[0].kill != "m9" || c.events[1].cult != 30 {
		t.Fatalf("events %+v", c.events)
	}
}

func TestRecorderPerQuestRows(t *testing.T) {
	t0 := time.Unix(1000, 0)
	r := newCh1Recorder(t0)
	r.enter("tutorial", t0)
	r.kill("m_tut", t0.Add(time.Second))
	r.enter("pre:qa", t0.Add(2*time.Minute))
	r.enter("qa", t0.Add(3*time.Minute))
	r.kill("m9", t0.Add(4*time.Minute))
	r.kill("m9", t0.Add(4*time.Minute))
	r.death(t0.Add(5 * time.Minute))
	r.cultivation(50, pb.SourceClass_SOURCE_CLASS_NATURAL, t0.Add(5*time.Minute))
	r.submitted("qa", t0.Add(6*time.Minute))
	r.enter("pre:qb", t0.Add(6*time.Minute))
	r.cultivation(200, pb.SourceClass_SOURCE_CLASS_QUEST, t0.Add(6*time.Minute)) // qa's reward lands after the submit
	r.gateWait("node 2 (had 1)", 90*time.Second)
	r.cultivation(70, pb.SourceClass_SOURCE_CLASS_NATURAL, t0.Add(7*time.Minute))
	r.enter("qb", t0.Add(9*time.Minute))
	rows := r.questRows([]string{"qa", "qb"})
	if len(rows) != 2 {
		t.Fatalf("rows %+v", rows)
	}
	qa, qb := rows[0], rows[1]
	if qa.Duration != 3*time.Minute || qa.Kills["m9"] != 2 || qa.Deaths != 1 || qa.Cultivation != 250 || !qa.Submitted {
		t.Fatalf("qa %+v", qa)
	}
	if qb.PreDuration != 3*time.Minute || qb.GateWait != 90*time.Second || qb.Gate != "node 2 (had 1)" || qb.PreCultivation != 70 || qb.Submitted {
		t.Fatalf("qb %+v", qb)
	}
	md := r.markdown([]string{"qa", "qb"}, t0.Add(9*time.Minute))
	for _, want := range []string{"| qa |", "m9×2", "node 2 (had 1)", "tutorial"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown lacks %q:\n%s", want, md)
		}
	}
}

// The submit result's cultivation grant counts once for its quest, even
// if a QUEST-sourced CultivationChanged follows.
func TestRecorderRewardFromGrants(t *testing.T) {
	t0 := time.Unix(1000, 0)
	r := newCh1Recorder(t0)
	r.enter("qa", t0)
	r.submitted("qa", t0.Add(time.Minute))
	r.rewardCultivation("qa", 25)
	r.enter("pre:qb", t0.Add(time.Minute))
	r.cultivation(25, pb.SourceClass_SOURCE_CLASS_QUEST, t0.Add(time.Minute))
	if got := r.phase("qa").Cultivation; got != 25 {
		t.Fatalf("qa cultivation %d, want 25", got)
	}
	if got := r.phase("pre:qb").Cultivation; got != 0 {
		t.Fatalf("pre:qb cultivation %d, want 0", got)
	}
}

func TestProgressSignatureChangesOnProgress(t *testing.T) {
	c := newCh1State()
	c.quests["qa"] = &pb.QuestTrack{QuestId: "qa", Objectives: []*pb.QuestObjective{{ObjectiveId: "o", Current: 0}}}
	a := c.signature()
	c.quests["qa"].Objectives[0].Current = 1
	if c.signature() == a {
		t.Fatal("objective progress must change the signature")
	}
	b := c.signature()
	c.cult = 5
	if c.signature() == b {
		t.Fatal("cultivation must change the signature")
	}
}
