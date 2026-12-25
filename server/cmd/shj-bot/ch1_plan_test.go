package main

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// testCh1Data is a two-quest chain with one tutorial flow, shaped like the
// chapter-one configuration but with made-up IDs: the planner must not
// know any real quest ID.
func testCh1Data() *ch1Data {
	return &ch1Data{
		chain: []ch1Quest{
			{id: "qa", acceptNPC: "npc_a", submitNPC: "npc_a", requiredNode: 1},
			{id: "qb", acceptNPC: "npc_b", submitNPC: "npc_c", requiredNode: 2, prereqs: []string{"qa"}},
		},
		objectives: map[string]ch1Objective{
			"o_talk":  {kind: objChoice},
			"o_touch": {kind: objInteract},
			"o_kill":  {kind: objKill, monsters: []string{"m9"}},
			"o_visit": {kind: objVisit},
			"o_dodge": {kind: objMechanic},
		},
		tutorial: map[string]ch1TutorialStep{
			"t_move":  {completion: tutEnterRadius},
			"t_kill":  {completion: tutLegalKill, targets: []string{"m_tut"}},
			"t_equip": {completion: tutEquip},
			"t_skill": {completion: tutSkillKill, targets: []string{"m_tut"}},
			"t_talk":  {completion: tutDialogue, npc: "npc_a"},
			"t_panel": {completion: tutPanel},
		},
		npcPos: map[string]geom.Pt{"npc_a": {X: 1000, Y: 2000}, "npc_b": {X: 5000, Y: 5000}},
	}
}

func worldHighlight(x, y int32) *pb.TutorialHighlight {
	return &pb.TutorialHighlight{Target: &pb.TutorialHighlight_World{World: &pb.TutorialWorldMarker{Position: &pb.Vec2{XMm: x, YMm: y}}}}
}

func forcedStep(id string, hl ...*pb.TutorialHighlight) *pb.TutorialStep {
	return &pb.TutorialStep{FlowId: "f", StepId: id, Mode: pb.TutorialMode_TUTORIAL_MODE_FORCED, Highlights: hl}
}

func TestPlanTutorialSteps(t *testing.T) {
	d := testCh1Data()
	cases := []struct {
		name string
		step *pb.TutorialStep
		want ch1Step
	}{
		{"enter radius walks to the world marker", forcedStep("t_move", worldHighlight(48000, 72000)),
			ch1Step{kind: stepWalk, pos: geom.Pt{X: 48000, Y: 72000}, hasPos: true, phase: phaseTutorial}},
		{"legal kill hunts the target with the basic attack", forcedStep("t_kill", worldHighlight(10, 20)),
			ch1Step{kind: stepKill, pos: geom.Pt{X: 10, Y: 20}, hasPos: true, templates: []string{"m_tut"}, basicOnly: true, phase: phaseTutorial}},
		{"equip", forcedStep("t_equip"), ch1Step{kind: stepEquip, phase: phaseTutorial}},
		{"skill kill leads with a skill", forcedStep("t_skill", worldHighlight(10, 20)),
			ch1Step{kind: stepKill, pos: geom.Pt{X: 10, Y: 20}, hasPos: true, templates: []string{"m_tut"}, useSkill: true, phase: phaseTutorial}},
		{"dialogue talks to the step's NPC", forcedStep("t_talk"),
			ch1Step{kind: stepTalk, npc: "npc_a", pos: geom.Pt{X: 1000, Y: 2000}, hasPos: true, phase: phaseTutorial}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := planCh1(ch1View{data: d, tutorial: c.step, node: 1, done: map[string]bool{}})
			assertStep(t, got, c.want)
		})
	}
}

// Optional tutorial flows (panel actions) never block the quest chain.
func TestPlanIgnoresOptionalTutorial(t *testing.T) {
	d := testCh1Data()
	step := &pb.TutorialStep{StepId: "t_panel", Mode: pb.TutorialMode_TUTORIAL_MODE_OPTIONAL}
	got := planCh1(ch1View{data: d, tutorial: step, node: 1, done: map[string]bool{}})
	assertStep(t, got, ch1Step{kind: stepTalk, npc: "npc_a", quest: "qa", pos: geom.Pt{X: 1000, Y: 2000}, hasPos: true, phase: "pre:qa"})
}

func objective(id string, done bool, pos *pb.Vec2) *pb.QuestObjective {
	return &pb.QuestObjective{ObjectiveId: id, Done: done, TargetPosition: pos, TargetMapId: mapIf(pos)}
}

func mapIf(p *pb.Vec2) string {
	if p == nil {
		return ""
	}
	return "w"
}

func TestPlanActiveQuestObjectives(t *testing.T) {
	d := testCh1Data()
	at := &pb.Vec2{XMm: 7000, YMm: 8000}
	talk := objective("o_talk", false, nil)
	talk.Dialogue = &pb.DialogueView{Lines: []*pb.DialogueLine{{SpeakerNpcId: "npc_b"}}}
	touch := objective("o_touch", false, at)
	touch.InteractMarkerId = "int_1"
	cases := []struct {
		name string
		objs []*pb.QuestObjective
		want ch1Step
	}{
		{"choice talks to the dialogue speaker", []*pb.QuestObjective{talk},
			ch1Step{kind: stepTalk, npc: "npc_b", quest: "qa", pos: geom.Pt{X: 5000, Y: 5000}, hasPos: true, phase: "qa"}},
		{"interact goes to the server's target position with the marker", []*pb.QuestObjective{objective("o_talk", true, nil), touch},
			ch1Step{kind: stepInteract, marker: "int_1", quest: "qa", pos: geom.Pt{X: 7000, Y: 8000}, hasPos: true, phase: "qa"}},
		{"kill hunts the configured monsters at the pool center", []*pb.QuestObjective{objective("o_kill", false, at)},
			ch1Step{kind: stepKill, templates: []string{"m9"}, quest: "qa", pos: geom.Pt{X: 7000, Y: 8000}, hasPos: true, phase: "qa"}},
		{"visit walks to the landmark", []*pb.QuestObjective{objective("o_visit", false, at)},
			ch1Step{kind: stepWalk, quest: "qa", pos: geom.Pt{X: 7000, Y: 8000}, hasPos: true, phase: "qa"}},
		{"mechanic engages the quest's kill monsters", []*pb.QuestObjective{objective("o_kill", true, at), objective("o_dodge", false, nil)},
			ch1Step{kind: stepKill, templates: []string{"m9"}, quest: "qa", pos: geom.Pt{X: 7000, Y: 8000}, hasPos: true, phase: "qa", mechanic: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q := &pb.QuestTrack{QuestId: "qa", State: pb.QuestState_QUEST_STATE_ACTIVE, Objectives: c.objs}
			got := planCh1(ch1View{data: d, quests: []*pb.QuestTrack{q}, node: 1, done: map[string]bool{}})
			assertStep(t, got, c.want)
		})
	}
}

func TestPlanSubmitUsesServerSubmitPosition(t *testing.T) {
	d := testCh1Data()
	q := &pb.QuestTrack{QuestId: "qb", State: pb.QuestState_QUEST_STATE_COMPLETABLE, SubmitNpcId: "npc_c",
		SubmitMapId: "w", SubmitPosition: &pb.Vec2{XMm: 9000, YMm: 9100}}
	got := planCh1(ch1View{data: d, quests: []*pb.QuestTrack{q}, node: 2, done: map[string]bool{"qa": true}})
	assertStep(t, got, ch1Step{kind: stepTalk, npc: "npc_c", quest: "qb", pos: geom.Pt{X: 9000, Y: 9100}, hasPos: true, phase: "qb"})
}

func TestPlanNextQuestAndNodeGate(t *testing.T) {
	d := testCh1Data()
	got := planCh1(ch1View{data: d, node: 1, done: map[string]bool{"qa": true}})
	assertStep(t, got, ch1Step{kind: stepGrind, quest: "qb", needNode: 2, pos: geom.Pt{X: 5000, Y: 5000}, hasPos: true, phase: "pre:qb", gate: true})
	got = planCh1(ch1View{data: d, node: 2, done: map[string]bool{"qa": true}})
	assertStep(t, got, ch1Step{kind: stepTalk, npc: "npc_b", quest: "qb", pos: geom.Pt{X: 5000, Y: 5000}, hasPos: true, phase: "pre:qb"})
	got = planCh1(ch1View{data: d, node: 2, done: map[string]bool{"qa": true, "qb": true}})
	if got.kind != stepFinished {
		t.Fatalf("chain done: got %+v", got)
	}
}

// A quest seen active proves its prerequisites were completed (the bot may
// have reconnected and lost its own record).
func TestDoneFromActivePrereqs(t *testing.T) {
	d := testCh1Data()
	done := map[string]bool{}
	d.markPrereqsDone([]*pb.QuestTrack{{QuestId: "qb", State: pb.QuestState_QUEST_STATE_ACTIVE}}, done)
	if !done["qa"] || done["qb"] {
		t.Fatalf("done = %v", done)
	}
}

func assertStep(t *testing.T, got, want ch1Step) {
	t.Helper()
	got.why = ""
	if got.kind != want.kind || got.pos != want.pos || got.hasPos != want.hasPos || got.npc != want.npc || got.quest != want.quest ||
		got.marker != want.marker || got.basicOnly != want.basicOnly || got.useSkill != want.useSkill || got.needNode != want.needNode ||
		got.phase != want.phase || got.gate != want.gate || got.mechanic != want.mechanic || !sameStrings(got.templates, want.templates) {
		t.Fatalf("step\n got %+v\nwant %+v", got, want)
	}
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
