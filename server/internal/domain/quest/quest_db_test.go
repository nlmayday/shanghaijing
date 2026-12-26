package quest_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ---- QUEST_ACCEPT: the four cases ----

func TestAcceptCreatesTheInstance(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	if got := v.state(t, char, "q_kill"); got != "ACTIVE" {
		t.Fatalf("state %q", got)
	}
	if n := v.int(t, `SELECT count(*) FROM quest_objective_progress p JOIN quest_instances i USING (quest_instance_id)
		WHERE i.character_id = $1 AND p.progress = 0`, char); n != 2 {
		t.Fatalf("%d objective rows at 0, want 2", n)
	}
	evs := v.events.named(quest.EventAccepted)
	if len(evs) != 1 || evs[0].Account != acct || evs[0].Character != char {
		t.Fatalf("accepted events %+v", evs)
	}
	if st := v.states(t, char)["q_kill"]; st != quest.Active {
		t.Fatalf("derived state %s", st)
	}
}

func TestAcceptReplaysTheSameRequest(t *testing.T) {
	v := newEnv(t)
	first := v.accept(t, char, "a1", "q_kill")
	ok(t, first)
	again := v.accept(t, char, "a1", "q_kill")
	ok(t, again)
	if again.GetCommittedAtUnixMs() != first.GetCommittedAtUnixMs() || again.GetRootEventId() != first.GetRootEventId() {
		t.Fatal("replay is not the stored result")
	}
	if n := v.int(t, `SELECT count(*) FROM quest_instances WHERE character_id = $1`, char); n != 1 {
		t.Fatalf("%d instances, want 1", n)
	}
	if n := len(v.events.named(quest.EventAccepted)); n != 1 {
		t.Fatalf("%d accepted events, want 1", n)
	}
	// A second request for the quest in progress is refused.
	refused(t, v.accept(t, char, "a2", "q_kill"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
}

func TestConcurrentAcceptOnlyOneSucceeds(t *testing.T) {
	v := newEnv(t)
	const n = 8
	res := make([]*pb.AssetCommandResult, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = v.accept(t, char, fmt.Sprintf("c%d", i), "q_kill")
		}()
	}
	wg.Wait()
	wins := 0
	for _, r := range res {
		switch {
		case r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS:
			wins++
		case r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE:
			t.Errorf("loser %s %s", r.GetResult(), r.GetErrorCode())
		}
	}
	if wins != 1 {
		t.Fatalf("%d accepts succeeded, want 1", wins)
	}
	if c := v.int(t, `SELECT count(*) FROM quest_instances WHERE character_id = $1`, char); c != 1 {
		t.Fatalf("%d instances", c)
	}
}

func TestAcceptFailingCommitChangesNothing(t *testing.T) {
	v := newEnv(t)
	v.failAt = true
	if r := v.accept(t, char, "a1", "q_kill"); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("accept committed through the injected failure")
	}
	if n := v.int(t, `SELECT count(*) FROM quest_instances`); n != 0 {
		t.Fatalf("%d instances after a failed commit", n)
	}
	if n := v.int(t, `SELECT count(*) FROM quest_objective_progress`); n != 0 {
		t.Fatalf("%d objective rows after a failed commit", n)
	}
	if len(v.events.named(quest.EventAccepted)) != 0 {
		t.Fatal("event emitted for a failed commit")
	}
	v.failAt = false
	ok(t, v.accept(t, char, "a1", "q_kill"))
}

// ---- QUEST_ABANDON: the four cases ----

func TestAbandonResetsProgressAndAllowsReaccept(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	v.apply(t, killEvent(char, "drop:1", "mob_a"))
	ok(t, v.abandon(t, char, "x1", "q_kill"))
	if got := v.state(t, char, "q_kill"); got != "ABANDONED" {
		t.Fatalf("instance state %q", got)
	}
	if st := v.states(t, char)["q_kill"]; st != quest.Available {
		t.Fatalf("after abandon the quest is %s, want AVAILABLE", st)
	}
	if evs := v.events.named(quest.EventAbandoned); len(evs) != 1 {
		t.Fatalf("abandoned events %d", len(evs))
	}
	ok(t, v.accept(t, char, "a2", "q_kill"))
	if p := v.progress(t, char, "q_kill", "o_kill"); p != 0 {
		t.Fatalf("re-accepted progress %d, want 0", p)
	}
	if a := v.int(t, `SELECT max(attempt) FROM quest_instances WHERE character_id = $1`, char); a != 2 {
		t.Fatalf("attempt %d", a)
	}
	// The old root event counts again on the new instance (progress from zero).
	v.apply(t, killEvent(char, "drop:1", "mob_a"))
	if p := v.progress(t, char, "q_kill", "o_kill"); p != 1 {
		t.Fatalf("progress %d", p)
	}
}

func TestAbandonReplaysAndRefuses(t *testing.T) {
	v := newEnv(t)
	refused(t, v.abandon(t, char, "x0", "q_kill"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_ACTIVE)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	first := v.abandon(t, char, "x1", "q_kill")
	ok(t, first)
	again := v.abandon(t, char, "x1", "q_kill")
	ok(t, again)
	if again.GetCommittedAtUnixMs() != first.GetCommittedAtUnixMs() {
		t.Fatal("replay is not the stored result")
	}
	if n := len(v.events.named(quest.EventAbandoned)); n != 1 {
		t.Fatalf("%d abandoned events", n)
	}
	refused(t, v.abandon(t, char, "x2", "q_kill"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_ACTIVE)
}

func TestMainQuestCannotBeAbandoned(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_main"))
	refused(t, v.abandon(t, char, "x1", "q_main"), pb.ErrorCode_ERROR_CODE_QUEST_ABANDON_NOT_ALLOWED)
	if got := v.state(t, char, "q_main"); got != "ACTIVE" {
		t.Fatalf("state %q", got)
	}
}

func TestConcurrentAbandonOnlyOneSucceeds(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	const n = 6
	res := make([]*pb.AssetCommandResult, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = v.abandon(t, char, fmt.Sprintf("x%d", i), "q_kill")
		}()
	}
	wg.Wait()
	wins := 0
	for _, r := range res {
		if r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
			wins++
		} else if r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_QUEST_NOT_ACTIVE {
			t.Errorf("loser %s %s", r.GetResult(), r.GetErrorCode())
		}
	}
	if wins != 1 {
		t.Fatalf("%d abandons succeeded", wins)
	}
}

func TestAbandonFailingCommitChangesNothing(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	v.apply(t, killEvent(char, "drop:1", "mob_a"))
	v.failAt = true
	if r := v.abandon(t, char, "x1", "q_kill"); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("abandon committed through the injected failure")
	}
	v.failAt = false
	if got := v.state(t, char, "q_kill"); got != "ACTIVE" {
		t.Fatalf("state %q", got)
	}
	if p := v.progress(t, char, "q_kill", "o_kill"); p != 1 {
		t.Fatalf("progress %d", p)
	}
}

// ---- DIALOGUE_CHOOSE: the four cases ----

func TestChooseCompletesTheChoiceObjective(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_main"))
	ok(t, v.choose(t, char, "d1", "dlg_1", "go"))
	if p := v.progress(t, char, "q_main", "o_choice"); p != 1 {
		t.Fatalf("choice progress %d", p)
	}
	if got := v.int(t, `SELECT count(*) FROM quest_objective_progress WHERE choice_option_id = 'go'`); got != 1 {
		t.Fatal("chosen option not recorded")
	}
	evs := v.events.named(quest.EventProgressed)
	if len(evs) != 1 || evs[0].Account != acct {
		t.Fatalf("progressed events %+v", evs)
	}
}

func TestChooseRefusals(t *testing.T) {
	v := newEnv(t)
	// No active choice objective takes the option.
	refused(t, v.choose(t, char, "d0", "dlg_1", "go"), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	ok(t, v.accept(t, char, "a1", "q_main"))
	refused(t, v.choose(t, char, "d1", "dlg_1", "nope"), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	refused(t, v.choose(t, char, "d2", "dlg_x", "go"), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	// Another dialogue offering the same option is not the objective's.
	refused(t, v.choose(t, char, "d3", "dlg_other", "go"), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	first := v.choose(t, char, "d4", "dlg_1", "go")
	ok(t, first)
	again := v.choose(t, char, "d4", "dlg_1", "go")
	ok(t, again)
	if again.GetRootEventId() != first.GetRootEventId() {
		t.Fatal("replay is not the stored result")
	}
	// The objective is done: the dialogue has moved on.
	refused(t, v.choose(t, char, "d5", "dlg_1", "ask"), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	if n := len(v.events.named(quest.EventProgressed)); n != 1 {
		t.Fatalf("%d progressed events", n)
	}
}

func TestConcurrentChooseOnlyOneCounts(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_main"))
	const n = 6
	res := make([]*pb.AssetCommandResult, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = v.choose(t, char, fmt.Sprintf("d%d", i), "dlg_1", "go")
		}()
	}
	wg.Wait()
	wins := 0
	for _, r := range res {
		if r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
			wins++
		}
	}
	if wins != 1 || v.progress(t, char, "q_main", "o_choice") != 1 {
		t.Fatalf("%d chooses succeeded", wins)
	}
}

func TestUncommittedChoiceRestoresToUnchosen(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_main"))
	v.failAt = true
	if r := v.choose(t, char, "d1", "dlg_1", "go"); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("choice committed through the injected failure")
	}
	v.failAt = false
	if n := v.int(t, `SELECT count(*) FROM quest_objective_progress WHERE choice_option_id IS NOT NULL`); n != 0 {
		t.Fatal("uncommitted choice stored")
	}
	log, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	o := objectiveOf(t, log, "q_main", "o_choice")
	if o.GetCurrent() != 0 || o.GetDone() {
		t.Fatalf("after reconnect the choice is %v", o)
	}
	if o.GetDialogue().GetDialogueId() != "dlg_1" {
		t.Fatalf("choice objective dialogue %v", o.GetDialogue())
	}
}

// ---- progress ----

func TestEachObjectiveTypeProgresses(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_main"))
	ok(t, v.accept(t, char, "a3", "q_mech"))
	steps := []struct {
		ev              quest.Event
		questID, obj    string
		want            int64
		wrongRef, wrong quest.Event
	}{
		{ev: killEvent(char, "drop:1", "mob_b"), questID: "q_kill", obj: "o_kill", want: 1},
		{ev: quest.Event{Character: char, Kind: quest.KindVisitLandmark, Ref: "lm_a", RootEventID: "waystone:1"},
			questID: "q_kill", obj: "o_lm", want: 1},
		{ev: quest.Event{Character: char, Kind: quest.KindInteract, Ref: "m1", MapID: "w01", RootEventID: "int:1"},
			questID: "q_main", obj: "o_interact", want: 1},
		{ev: quest.Event{Character: char, Kind: quest.KindMechanic, Ref: "mech_a", RootEventID: "mech:1"},
			questID: "q_mech", obj: "o_mech", want: 1},
		{ev: quest.Event{Character: char, Kind: quest.KindVisitRegion, Ref: "r1", RootEventID: "region:1"},
			questID: "q_mech", obj: "o_region", want: 1},
	}
	completed := 0
	for _, s := range steps {
		s.ev.At = t0
		a := v.apply(t, s.ev)
		if !a.Changed {
			t.Errorf("%s did not change anything", s.obj)
		}
		for _, ev := range a.Events {
			if ev.Name == quest.EventCompleted {
				completed++
			}
			if ev.Account != acct {
				t.Errorf("event %s without the account", ev.Name)
			}
		}
		if p := v.progress(t, char, s.questID, s.obj); p != s.want {
			t.Errorf("%s progress %d, want %d", s.obj, p, s.want)
		}
	}
	// Wrong references count for nothing.
	for _, ev := range []quest.Event{
		killEvent(char, "drop:9", "mob_z"),
		{Character: char, Kind: quest.KindInteract, Ref: "m1", MapID: "w02", RootEventID: "int:9"},
		{Character: char, Kind: quest.KindVisitRegion, Ref: "lm_a", RootEventID: "region:9"},
	} {
		if a := v.apply(t, ev); a.Changed {
			t.Errorf("%+v changed progress", ev)
		}
	}
	if st := v.state(t, char, "q_mech"); st != "COMPLETABLE" {
		t.Fatalf("q_mech %s, want COMPLETABLE", st)
	}
	if completed != 1 {
		t.Fatalf("completed events %d", completed)
	}
}

func TestCollectCountsAmountsUpToTheTarget(t *testing.T) {
	v := newEnv(t)
	v.complete(t, char, "q_main")
	ok(t, v.accept(t, char, "a1", "q_after"))
	v.apply(t, quest.Event{Character: char, Kind: quest.KindCollect, Ref: "it_a", Amount: 5, RootEventID: "pick:1"})
	if p := v.progress(t, char, "q_after", "o_collect"); p != 2 {
		t.Fatalf("collect progress %d, want the target 2", p)
	}
	if st := v.state(t, char, "q_after"); st != "COMPLETABLE" {
		t.Fatalf("state %s", st)
	}
}

func TestSameRootEventCountsOncePerObjective(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	v.apply(t, killEvent(char, "drop:1", "mob_a"))
	if a := v.apply(t, killEvent(char, "drop:1", "mob_a")); a.Changed {
		t.Fatal("the same root event counted twice")
	}
	v.apply(t, killEvent(char, "drop:2", "mob_a"))
	if p := v.progress(t, char, "q_kill", "o_kill"); p != 2 {
		t.Fatalf("progress %d, want 2", p)
	}
	if n := v.int(t, `SELECT count(*) FROM quest_progress_events`); n != 2 {
		t.Fatalf("%d progress events", n)
	}
}

func TestKillCountsOnlyQualifiedCharacters(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, other, "b1", "q_kill"))
	v.kill(t, quest.Kill{RootEventID: "drop:1", MonsterID: "mob_a", Eligible: []int64{char}, At: t0})
	if p, q := v.progress(t, char, "q_kill", "o_kill"), v.progress(t, other, "q_kill", "o_kill"); p != 1 || q != 0 {
		t.Fatalf("eligible %d, not eligible %d", p, q)
	}
	if a := v.kill(t, quest.Kill{RootEventID: "drop:2", MonsterID: "mob_a", Eligible: []int64{char}, Summoned: true,
		At: t0}); a.Changed {
		t.Fatal("a summon's death counted")
	}
	if a := v.kill(t, quest.Kill{RootEventID: "drop:3", MonsterID: "mob_a", Eligible: []int64{char},
		Rewardless: true, At: t0}); a.Changed {
		t.Fatal("a rewardless death counted")
	}
	a := v.kill(t, quest.Kill{RootEventID: "drop:4", MonsterID: "mob_a", Eligible: []int64{other, char}, At: t0})
	if !a.Changed || v.progress(t, char, "q_kill", "o_kill") != 2 || v.progress(t, other, "q_kill", "o_kill") != 1 {
		t.Fatal("shared qualification not counted for both")
	}
}

func TestAcceptFreezesVersionsAgainstHotUpdates(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	var qv, ov, rv string
	if err := v.f.Pool.QueryRow(context.Background(), `SELECT quest_version, objective_version, reward_version
		FROM quest_instances`).Scan(&qv, &ov, &rv); err != nil {
		t.Fatal(err)
	}
	if qv != "q_kill@1" || ov != "o_kill@1,o_lm@1" || rv != "none" {
		t.Fatalf("frozen %q %q %q", qv, ov, rv)
	}
	// Hot update: the kill objective now needs 5 of another monster.
	s := testConfig()
	for _, o := range s[quest.ObjectivesTable] {
		if o["id"] == "o_kill" {
			o["count"], o["content_version"], o["monster_ids"] = int64(5), int64(2), anys("mob_new")
		}
	}
	v.rules = bindTest(t, s)
	for i := range 4 {
		v.apply(t, killEvent(char, fmt.Sprintf("drop:%d", i), "mob_a"))
	}
	if p := v.progress(t, char, "q_kill", "o_kill"); p != 3 {
		t.Fatalf("progress %d, want the frozen target 3", p)
	}
}

// Accept freezes the reward bundle's snapshot with the instance (P2-B14,
// 总指挥 2026-12-15 option b): a quest without a bundle freezes "{}".
func TestAcceptFreezesTheRewardSnapshot(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_main"))
	ok(t, v.accept(t, char, "a2", "q_kill"))
	for quest, want := range map[string]string{"q_main": `{"id": "rb_main", "cultivation": 7}`, "q_kill": `{}`} {
		got := v.str(t, `SELECT reward_snapshot::text FROM quest_instances WHERE quest_id = $1`, quest)
		if got != want {
			t.Errorf("%s snapshot %s, want %s", quest, got, want)
		}
	}
}

func TestMainQuestSurvivesTheBusinessDay(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_main"))
	ok(t, v.choose(t, char, "d1", "dlg_1", "go"))
	before, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	v.clk.Advance(49 * time.Hour) // past two 05:00 switches
	after, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	if after.Version != before.Version || v.state(t, char, "q_main") != "ACTIVE" ||
		objectiveOf(t, after, "q_main", "o_choice").GetCurrent() != 1 {
		t.Fatal("the main quest changed across business days")
	}
}

func TestPrerequisitesHideTheQuest(t *testing.T) {
	v := newEnv(t)
	st := v.states(t, char)
	if st["q_after"] != quest.Hidden || st["q_main"] != quest.Available {
		t.Fatalf("states %v", st)
	}
	refused(t, v.accept(t, char, "a1", "q_after"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	refused(t, v.accept(t, char, "a2", "q_nowhere"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	v.complete(t, char, "q_main")
	st = v.states(t, char)
	if st["q_after"] != quest.Available || st["q_main"] != quest.Completed {
		t.Fatalf("states after q_main %v", st)
	}
	refused(t, v.accept(t, char, "a3", "q_main"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	ok(t, v.accept(t, char, "a4", "q_after"))
}

// A quest with an accept NPC is accepted only through that NPC; one
// without takes any (the world already checked the distance).
func TestAcceptOnlyAtTheAcceptNPC(t *testing.T) {
	v := newEnv(t)
	v.npc = "npc_other"
	refused(t, v.accept(t, char, "a1", "q_main"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	ok(t, v.accept(t, char, "a2", "q_kill"))
	v.npc = "npc_lu"
	ok(t, v.accept(t, char, "a3", "q_main"))
	evs := v.events.named(quest.EventAccepted)
	if f, found := field(evs[len(evs)-1], "source_npc"); !found || f.Str != "npc_lu" {
		t.Fatalf("source_npc %+v", f)
	}
}

func TestAcceptCountsDiscoveredLandmarks(t *testing.T) {
	v := newEnv(t)
	v.exec(t, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at, request_id,
		root_event_id) VALUES ($1, 'lm_a', 'w01', $2, 'waystone:11:lm_a', 'waystone:11:lm_a')`, char, t0)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	if p := v.progress(t, char, "q_kill", "o_lm"); p != 1 {
		t.Fatalf("discovered landmark progress %d", p)
	}
}

// ---- the read model ----

func TestLogMatchesTheDatabase(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_main"))
	v.apply(t, killEvent(char, "drop:1", "mob_a"))
	log, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	// ISS-325①: the main quest is placed ahead of the earlier side quest.
	if len(log.Tracks) != 2 || log.Tracks[1].GetQuestId() != "q_kill" || !log.Tracks[1].GetTracked() ||
		log.Tracks[1].GetTrackOrder() != 2 || log.Tracks[0].GetKind() != pb.QuestKind_QUEST_KIND_MAIN ||
		log.Tracks[0].GetTrackOrder() != 1 {
		t.Fatalf("tracks %v", log.Tracks)
	}
	k := objectiveOf(t, log, "q_kill", "o_kill")
	if k.GetCurrent() != 1 || k.GetRequired() != 3 || k.GetDone() || k.GetDescKey() != "loc.quest.obj.o_kill" {
		t.Fatalf("kill objective %v", k)
	}
	if log.Tracks[1].GetTitleKey() != "loc.quest.q_kill.name" || log.Tracks[1].GetState() != pb.QuestState_QUEST_STATE_ACTIVE {
		t.Fatalf("track %v", log.Tracks[1])
	}
	want := map[quest.Watch]bool{{Kind: quest.KindKill, Ref: "mob_a", Progress: 1}: true, {Kind: quest.KindKill, Ref: "mob_b", Progress: 1}: true,
		{Kind: quest.KindVisitLandmark, Ref: "lm_a"}: true, {Kind: quest.KindChoice, Ref: "go"}: true,
		{Kind: quest.KindChoice, Ref: "ask"}: true, {Kind: quest.KindInteract, Ref: "m1"}: true}
	if len(log.Watches) != len(want) {
		t.Fatalf("watches %v", log.Watches)
	}
	for _, w := range log.Watches {
		if !want[w] {
			t.Errorf("unexpected watch %v", w)
		}
	}
	// Any committed change raises the version.
	v.apply(t, killEvent(char, "drop:2", "mob_a"))
	later, err := v.book.Log(context.Background(), char)
	if err != nil || later.Version <= log.Version {
		t.Fatalf("version %d after %d (%v)", later.Version, log.Version, err)
	}
}

func TestLogOffersQuestsByNPC(t *testing.T) {
	v := newEnv(t)
	log, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	offers := map[string]quest.Offer{}
	for _, o := range log.Offers {
		offers[o.Entry.GetQuestId()] = o
	}
	m, found := offers["q_main"]
	if !found || m.NPC != "npc_lu" || m.Entry.GetState() != pb.QuestState_QUEST_STATE_AVAILABLE ||
		m.Entry.GetDialogue().GetDialogueId() != "dlg_0" || m.Entry.GetTitleKey() != "loc.quest.q_main.name" {
		t.Fatalf("q_main offer %+v", m)
	}
	if _, listed := offers["q_after"]; listed {
		t.Fatal("hidden quest offered")
	}
	if _, listed := offers["q_kill"]; listed {
		t.Fatal("a quest without accept_npc_id offered by an NPC")
	}
	// A completable quest is offered by its submit NPC; one in progress is not listed.
	v.complete(t, char, "q_main")
	ok(t, v.accept(t, char, "a1", "q_after"))
	if log, err = v.book.Log(context.Background(), char); err != nil {
		t.Fatal(err)
	}
	for _, o := range log.Offers {
		if o.Entry.GetQuestId() == "q_after" {
			t.Fatal("quest in progress offered")
		}
	}
	v.apply(t, quest.Event{Character: char, Kind: quest.KindCollect, Ref: "it_a", Amount: 2, RootEventID: "p:1"})
	if log, err = v.book.Log(context.Background(), char); err != nil {
		t.Fatal(err)
	}
	var sub *quest.Offer
	for i, o := range log.Offers {
		if o.Entry.GetQuestId() == "q_after" {
			sub = &log.Offers[i]
		}
	}
	if sub == nil || sub.NPC != "npc_lu" || sub.Entry.GetState() != pb.QuestState_QUEST_STATE_COMPLETABLE ||
		sub.Entry.GetDialogue() != nil {
		t.Fatalf("completable offer %+v", sub)
	}
}

func TestBookRecordCommitsAndEmits(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_mech"))
	changed, err := v.book.Record(context.Background(), quest.Event{Character: char, Kind: quest.KindMechanic,
		Ref: "mech_a", RootEventID: "mech:1"})
	if err != nil || !changed {
		t.Fatalf("record: changed %v err %v", changed, err)
	}
	changed, err = v.book.Record(context.Background(), quest.Event{Character: char, Kind: quest.KindMechanic,
		Ref: "mech_a", RootEventID: "mech:1"})
	if err != nil || changed {
		t.Fatalf("repeat: changed %v err %v", changed, err)
	}
	evs := v.events.named(quest.EventProgressed)
	if len(evs) != 1 || evs[0].Account != acct {
		t.Fatalf("progressed %+v", evs)
	}
}

func objectiveOf(t *testing.T, log quest.Log, questID, objective string) *pb.QuestObjective {
	t.Helper()
	for _, tr := range log.Tracks {
		if tr.GetQuestId() != questID {
			continue
		}
		for _, o := range tr.GetObjectives() {
			if o.GetObjectiveId() == objective {
				return o
			}
		}
	}
	t.Fatalf("%s/%s not in the log", questID, objective)
	return nil
}
