package main

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

func monsterAt(id uint64, template string, x, y int32, flags ...pb.EntityFlag) *pb.EntityAppearance {
	return &pb.EntityAppearance{Ref: &pb.EntityRef{EntityId: id, Kind: pb.EntityKind_ENTITY_KIND_MONSTER}, TemplateId: template,
		Move: &pb.EntityMove{Position: &pb.Vec2{XMm: x, YMm: y}}, LifeState: pb.LifeState_LIFE_STATE_ALIVE, Hp: 100, HpMax: 100, Flags: flags}
}

func enter(s *session, tick uint64, e ...*pb.EntityAppearance) {
	s.handle(frame(tick, &pb.Envelope{Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{Entered: e}}}))
}

// The interact receipt's group progress is the server's truth for the
// ordered group; a RESET clears it, and so does a new snapshot (group
// state lives only on the map).
func TestCh1StateKeepsGroupProgress(t *testing.T) {
	c := newCh1State()
	receipt := func(g *pb.InteractGroupProgress) {
		c.apply(inbound{env: &pb.Envelope{RequestId: "r", Payload: &pb.Envelope_InteractReceipt{InteractReceipt: &pb.InteractReceipt{
			MarkerId: "m1", Accepted: true, Group: g}}}})
	}
	receipt(&pb.InteractGroupProgress{GroupId: "g1", DoneMarkerIds: []string{"m1"}})
	if !sameStrings(c.groups["g1"], []string{"m1"}) {
		t.Fatalf("groups %v", c.groups)
	}
	receipt(&pb.InteractGroupProgress{GroupId: "g1", OrderReset: true})
	if len(c.groups["g1"]) != 0 {
		t.Fatalf("reset: groups %v", c.groups)
	}
	receipt(&pb.InteractGroupProgress{GroupId: "g1", DoneMarkerIds: []string{"m1", "m2"}})
	c.applySnapshot(&pb.WorldSnapshot{Self: &pb.SelfState{EntityId: 5}})
	if len(c.groups) != 0 {
		t.Fatalf("snapshot must clear group state: %v", c.groups)
	}
}

// Personal units are told by ENTITY_FLAG_PERSONAL; observe channels by
// their start, interruption and completion.
func TestCh1StateTracksPersonalUnitsAndObserveChannel(t *testing.T) {
	b, s := offlineCh1(t)
	enter(s, 2, monsterAt(40, "pu", 1000, 3000, pb.EntityFlag_ENTITY_FLAG_PERSONAL), monsterAt(41, "pu", 1000, 3000))
	if !b.c.personal[40] || b.c.personal[41] {
		t.Fatalf("personal %v", b.c.personal)
	}
	s.handle(frame(3, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_ChannelStarted{ChannelStarted: &pb.ChannelStarted{
		EntityId: 5, ChannelId: 9, Kind: pb.ChannelKind_CHANNEL_KIND_OBSERVE, TargetEntityId: 40}}})))
	if b.c.observing != 9 {
		t.Fatalf("observing %d", b.c.observing)
	}
	s.handle(frame(4, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_ChannelInterrupted{ChannelInterrupted: &pb.ChannelInterrupted{
		EntityId: 5, ChannelId: 9, Kind: pb.ChannelKind_CHANNEL_KIND_OBSERVE, Reason: pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_OUT_OF_RANGE}}})))
	if b.c.observing != 0 || b.c.observeBroken != 1 {
		t.Fatalf("interrupted: observing %d broken %d", b.c.observing, b.c.observeBroken)
	}
	s.handle(frame(5, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_ChannelStarted{ChannelStarted: &pb.ChannelStarted{
		EntityId: 5, ChannelId: 10, Kind: pb.ChannelKind_CHANNEL_KIND_OBSERVE}}},
		&pb.WorldEvent{Event: &pb.WorldEvent_ChannelCompleted{ChannelCompleted: &pb.ChannelCompleted{
			EntityId: 5, ChannelId: 10, Kind: pb.ChannelKind_CHANNEL_KIND_OBSERVE}}})))
	if b.c.observing != 0 || b.c.observeDone != 1 {
		t.Fatalf("completed: observing %d done %d", b.c.observing, b.c.observeDone)
	}
}

func observeStep() ch1Step {
	return ch1Step{kind: stepObserve, quest: "so", side: true, templates: []string{"pu"}, personal: true, rangeMm: 8000,
		pos: geom.Pt{X: 1000, Y: 2500}, hasPos: true, withinMm: 6000}
}

// Hold-to-observe: within range, one InteractRequest on the personal unit;
// while the channel runs nothing is sent (no attack, no cast, no second
// request); after an interruption it tries again.
func TestCh1BotObservesWithoutAttacking(t *testing.T) {
	b, s := offlineCh1(t)
	enter(s, 2, monsterAt(41, "pu", 1000, 4000), monsterAt(40, "pu", 1000, 5000, pb.EntityFlag_ENTITY_FLAG_PERSONAL))
	now := time.Unix(2001, 0)
	b.observe(observeStep(), now)
	out := sent(s)
	if len(out) != 1 || out[0].GetInteractRequest().GetTargetEntityId() != 40 || out[0].GetInteractRequest().GetMarkerId() != "" {
		t.Fatalf("want one observe request on 40, got %v", out)
	}
	s.handle(frame(3, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_ChannelStarted{ChannelStarted: &pb.ChannelStarted{
		EntityId: 5, ChannelId: 9, Kind: pb.ChannelKind_CHANNEL_KIND_OBSERVE, TargetEntityId: 40}}})))
	for i := 1; i <= 5; i++ {
		b.observe(observeStep(), now.Add(time.Duration(i)*time.Second))
	}
	if out := sent(s); len(out) != 0 {
		t.Fatalf("while observing nothing may be sent, got %v", out)
	}
	s.handle(frame(4, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_ChannelInterrupted{ChannelInterrupted: &pb.ChannelInterrupted{
		EntityId: 5, ChannelId: 9, Kind: pb.ChannelKind_CHANNEL_KIND_OBSERVE}}})))
	b.observe(observeStep(), now.Add(10*time.Second))
	if out := sent(s); len(out) != 1 || out[0].GetInteractRequest().GetTargetEntityId() != 40 {
		t.Fatalf("after the interruption: retry, got %v", out)
	}
}

// A personal-unit kill fights only the unit with the personal flag.
func TestCh1BotFightsOnlyThePersonalUnit(t *testing.T) {
	b, s := offlineCh1(t)
	enter(s, 2, monsterAt(41, "pu", 1000, 2600), monsterAt(40, "pu", 1100, 2600, pb.EntityFlag_ENTITY_FLAG_PERSONAL))
	b.fight(ch1Step{kind: stepKill, templates: []string{"pu"}, personal: true, pos: geom.Pt{X: 1000, Y: 2500}, hasPos: true, withinMm: 6000},
		time.Unix(2001, 0))
	if b.target != 40 {
		t.Fatalf("target %d, want the personal unit 40", b.target)
	}
}

// The re-entry walk (edge-triggered landmarks, ISS-362, and personal
// units that respawn only after leaving): in, wait, out past the edge,
// back in; each entry counts once.
func TestCircleStepWalksOutAndBackIn(t *testing.T) {
	center := geom.Pt{X: 0, Y: 0}
	free := func(geom.Pt) bool { return true }
	var st ch1Circle
	t0 := time.Unix(100, 0)
	goal, within := circleStep(&st, geom.Pt{X: 20000}, center, 8000, time.Second, t0, free)
	if goal != center || within >= 8000 || st.tries != 0 {
		t.Fatalf("outside: go in, got %v %d %+v", goal, within, st)
	}
	circleStep(&st, geom.Pt{X: 1000}, center, 8000, time.Second, t0, free)
	if st.tries != 1 || st.out {
		t.Fatalf("entered: %+v", st)
	}
	goal, _ = circleStep(&st, geom.Pt{X: 1000}, center, 8000, time.Second, t0.Add(2*time.Second), free)
	if !st.out || geom.Dist2(goal, center) <= 8000*8000 {
		t.Fatalf("waited: walk out past the edge, got %v %+v", goal, st)
	}
	circleStep(&st, goal, center, 8000, time.Second, t0.Add(3*time.Second), free)
	if st.out {
		t.Fatalf("outside again: turn back, %+v", st)
	}
	circleStep(&st, geom.Pt{X: 500}, center, 8000, time.Second, t0.Add(4*time.Second), free)
	if st.tries != 2 {
		t.Fatalf("second entry counts: %+v", st)
	}
}

// The accept NPC's menu is the truth: a side quest the bot went for is
// accepted only when the menu offers it, and skipped when it does not.
func TestCh1BotAcceptsSideQuestFromMenuOrSkips(t *testing.T) {
	b, s := offlineCh1(t)
	b.d.side = []ch1Side{sideQuest("sa", "o_touch")}
	b.done["qa"] = true
	b.c.node = 1
	b.d.chain[1].requiredNode = 5
	now := time.Unix(2001, 0)
	b.think(now)
	if b.step.kind != stepTalk || b.step.quest != "sa" || !b.step.side {
		t.Fatalf("step %v", b.step)
	}
	sent(s)
	s.handle(frame(2, &pb.Envelope{Payload: &pb.Envelope_NpcServiceMenu{NpcServiceMenu: menu()}}))
	b.think(now.Add(thinkEvery))
	if b.step.kind != stepGrind || len(b.sideSkip) != 1 {
		t.Fatalf("menu without sa: skip it and grind, step %v skip %v", b.step, b.sideSkip)
	}
	b.sideSkip = map[string]ch1SideSkip{}
	b.think(now.Add(2 * thinkEvery))
	sent(s)
	s.handle(frame(3, &pb.Envelope{Payload: &pb.Envelope_NpcServiceMenu{NpcServiceMenu: menu(
		&pb.NpcQuestEntry{QuestId: "sa", State: pb.QuestState_QUEST_STATE_AVAILABLE, Kind: pb.QuestKind_QUEST_KIND_SIDE})}}))
	b.think(now.Add(3 * thinkEvery))
	out := sent(s)
	if len(out) != 1 || out[0].GetAssetCommand().GetQuestAccept().GetQuestId() != "sa" {
		t.Fatalf("want QuestAccept sa, got %v", out)
	}
}

// Side quests are recorded from the tracker: accepted when they appear,
// completed when they leave it (auto-delivered) with the QUEST-sourced
// cultivation and spirit stones that came with the delivery.
func TestCh1BotRecordsSideQuestFromTracker(t *testing.T) {
	b, s := offlineCh1(t)
	b.d.side = []ch1Side{{id: "st", trigger: "lm_trig", prereqs: []string{"qa"}, objectives: []string{"o_touch"}}}
	b.d.stoneWallet = "spirit_stone"
	b.done["qa"] = true
	b.d.chain[1].requiredNode = 5
	now := time.Unix(2001, 0)
	b.step = ch1Step{kind: stepTrigger, quest: "st", side: true, gate: true, phase: "pre:qb"}
	s.handle(frame(2, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_QuestTrackerUpdate{QuestTrackerUpdate: &pb.QuestTrackerUpdate{
		Upserts: []*pb.QuestTrack{activeSide("st", objective("o_touch", false, nil))}}}})))
	b.think(now)
	s.handle(frame(3, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_CultivationChanged{CultivationChanged: &pb.CultivationChanged{
		Delta: 25, SourceClass: pb.SourceClass_SOURCE_CLASS_QUEST, State: &pb.CultivationState{RealmNode: 1}}}})))
	s.handle(frame(4, &pb.Envelope{Payload: &pb.Envelope_AssetViewSync{AssetViewSync: &pb.AssetViewSync{
		WalletEntries: []*pb.WalletEntryView{{EntryId: 1, CurrencyId: "spirit_stone", Direction: pb.WalletDirection_WALLET_DIRECTION_GAIN,
			Amount: 10, SourceClass: pb.SourceClass_SOURCE_CLASS_QUEST}}}}}))
	s.handle(frame(5, tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_QuestTrackerUpdate{QuestTrackerUpdate: &pb.QuestTrackerUpdate{
		RemovedQuestIds: []string{"st"}}}})))
	b.think(now.Add(90 * time.Second))
	rows := b.rec.sideRows()
	if !b.done["st"] || len(rows) != 1 {
		t.Fatalf("done %v rows %+v", b.done, rows)
	}
	r := rows[0]
	if r.Quest != "st" || r.Gate != "qb" || !r.Completed || r.DurationS != 90 || r.Cultivation != 25 || r.SpiritStones != 10 {
		t.Fatalf("row %+v", r)
	}
}

// The menu accepts a side quest only when the bot went for it; a
// faction-view screen is answered with its single confirm option.
func TestMenuSideQuestAndFactionView(t *testing.T) {
	d := testCh1Data()
	m := menu(&pb.NpcQuestEntry{QuestId: "sa", State: pb.QuestState_QUEST_STATE_AVAILABLE, Kind: pb.QuestKind_QUEST_KIND_SIDE})
	if got := chooseFromMenu(d, m, 1, ""); got.op != pb.AssetOperation_ASSET_OPERATION_UNSPECIFIED {
		t.Fatalf("not going for sa: %+v", got)
	}
	if got := chooseFromMenu(d, m, 1, "sa"); got.op != pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT || got.quest != "sa" {
		t.Fatalf("going for sa: %+v", got)
	}
	f := menu(&pb.NpcQuestEntry{QuestId: "sf", State: pb.QuestState_QUEST_STATE_ACTIVE, Dialogue: &pb.DialogueView{DialogueId: "dlg_f",
		Lines: []*pb.DialogueLine{{DialogueId: "dlg_f", SpeakerNpcId: "npc_walker", FactionClassId: "qmj",
			Options: []*pb.DialogueOption{{OptionId: "heard"}}}}}})
	want := menuCmd{op: pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE, quest: "sf", dialogue: "dlg_f", option: "heard"}
	if got := chooseFromMenu(d, f, 1, ""); got != want {
		t.Fatalf("faction view: got %+v want %+v", got, want)
	}
}
