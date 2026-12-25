package quest_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Concurrent accept caps and the HUD pin cap (14 §3; P2-B13b).

// withLimits is the test configuration with the given limits overridden.
func withLimits(over map[string]any) source {
	s := testConfig()
	l := limits()
	for k, v := range over {
		l[k] = v
	}
	s[limitsKey] = []map[string]any{l}
	return s
}

// withMechanicQuests adds n side quests "q_m<i>", each with one MECHANIC
// objective "o_m<i>", to s.
func withMechanicQuests(s source, n int) source {
	for i := 1; i <= n; i++ {
		qid, oid := fmt.Sprintf("q_m%02d", i), fmt.Sprintf("o_m%02d", i)
		s[quest.QuestsTable] = append(s[quest.QuestsTable], questRow(qid, "SIDE", nil, oid))
		s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
			objRow(oid, "MECHANIC", 2, 1, map[string]any{"mechanic_event_id": fmt.Sprintf("mech_%02d", i)}))
	}
	return s
}

// withTypedQuest adds a quest qid of type typ with one MECHANIC objective
// waiting for mechanic event "mech_<qid>" to s.
func withTypedQuest(s source, qid, typ string) source {
	oid := "o_" + qid
	s[quest.QuestsTable] = append(s[quest.QuestsTable], questRow(qid, typ, nil, oid))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow(oid, "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_" + qid}))
	return s
}

// slotFull checks a QUEST_SLOT_FULL refusal naming the quest kind and its
// cap (ISS-325②).
func slotFull(t *testing.T, r *pb.AssetCommandResult, kind pb.QuestKind, limit uint32) {
	t.Helper()
	refused(t, r, pb.ErrorCode_ERROR_CODE_QUEST_SLOT_FULL)
	if got := r.GetQuestSlotFull(); got.GetKind() != kind || got.GetCap() != limit {
		t.Fatalf("quest_slot_full %v, want kind %s cap %d", got, kind, limit)
	}
}

// tracks reads c's log as "quest:order:tracked:pinned" lines in log order.
func (v *env) tracks(t *testing.T, c int64) []string {
	t.Helper()
	log, err := v.book.Log(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	return trackLines(log)
}

func trackLines(log quest.Log) []string {
	var out []string
	for _, tr := range log.Tracks {
		out = append(out, fmt.Sprintf("%s:%d:%v:%v", tr.GetQuestId(), tr.GetTrackOrder(), tr.GetTracked(),
			tr.GetPinned()))
	}
	return out
}

func TestSlotFullIsReplayedByRequestID(t *testing.T) {
	v := newEnvWith(t, withLimits(map[string]any{"cap.side": int64(1)}))
	ok(t, v.accept(t, char, "a1", "q_kill"))
	body := &pb.AssetCommand{RequestId: "a2", Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT,
		Body: &pb.AssetCommand_QuestAccept{QuestAccept: &pb.QuestAccept{QuestId: "q_mech", NpcEntityId: 7}}}
	first := v.reply(t, char, body)
	slotFull(t, first.Result, pb.QuestKind_QUEST_KIND_SIDE, 1)
	// The slot frees, yet the same request_id answers with the stored refusal.
	ok(t, v.abandon(t, char, "x1", "q_kill"))
	again := v.reply(t, char, body)
	if !again.Replayed {
		t.Fatal("resend was executed again, want the stored result")
	}
	slotFull(t, again.Result, pb.QuestKind_QUEST_KIND_SIDE, 1)
	if !proto.Equal(first.Result, again.Result) {
		t.Fatalf("replayed result %v differs from %v", again.Result, first.Result)
	}
	if got := v.state(t, char, "q_mech"); got != "" {
		t.Fatalf("replay accepted the quest: state %q", got)
	}
}

func TestAutoPinOrderPutsTutorialAndMainFirst(t *testing.T) {
	s := withTypedQuest(withTypedQuest(testConfig(), "q_tut", "TUTORIAL"), "q_event", "WORLD_EVENT")
	v := newEnvWith(t, s)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_event"))
	ok(t, v.accept(t, char, "a3", "q_main"))
	ok(t, v.accept(t, char, "a4", "q_mech"))
	ok(t, v.accept(t, char, "a5", "q_tut"))
	want := []string{"q_tut:1:true:false", "q_main:2:true:false", "q_kill:3:true:false", "q_mech:4:true:false",
		"q_event:0:false:false"}
	if got := v.tracks(t, char); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("tracks %v, want %v", got, want)
	}
}

func TestAutoPinPriorityComesFromConfiguration(t *testing.T) {
	s := withTypedQuest(withLimits(map[string]any{"hud_pin_priority_type_ids": anys("SIDE")}), "q_tut", "TUTORIAL")
	v := newEnvWith(t, s)
	ok(t, v.accept(t, char, "a1", "q_tut"))
	ok(t, v.accept(t, char, "a2", "q_main"))
	ok(t, v.accept(t, char, "a3", "q_kill"))
	want := []string{"q_kill:1:true:false", "q_tut:2:true:false", "q_main:3:true:false"}
	if got := v.tracks(t, char); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("tracks %v, want %v", got, want)
	}
}

func TestAcceptRefusedAtTheTypeCapAndFreedByAbandonOrCompletion(t *testing.T) {
	v := newEnvWith(t, withLimits(map[string]any{"cap.side": int64(2)}))
	v.complete(t, char, "q_main") // q_after becomes available
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_mech"))
	slotFull(t, v.accept(t, char, "a3", "q_after"), pb.QuestKind_QUEST_KIND_SIDE, 2)
	if got := v.state(t, char, "q_after"); got != "" {
		t.Fatalf("refused accept left an instance in state %q", got)
	}
	// The cap is per character.
	ok(t, v.accept(t, other, "b1", "q_kill"))
	ok(t, v.accept(t, other, "b2", "q_mech"))

	// Abandoning frees the slot.
	ok(t, v.abandon(t, char, "x1", "q_kill"))
	ok(t, v.accept(t, char, "a4", "q_after"))
	slotFull(t, v.accept(t, char, "a5", "q_kill"), pb.QuestKind_QUEST_KIND_SIDE, 2)

	// Completing (the instance leaves the in-progress states) frees it too.
	v.exec(t, `UPDATE quest_instances SET state = 'COMPLETED', completed_at = $3, version = version + 1 WHERE character_id = $1
		AND quest_id = $2 AND state = 'ACTIVE'`, char, "q_mech", t0)
	ok(t, v.accept(t, char, "a6", "q_kill"))
}

func TestCompletableQuestStillHoldsItsSlot(t *testing.T) {
	v := newEnvWith(t, withLimits(map[string]any{"cap.side": int64(1)}))
	ok(t, v.accept(t, char, "a1", "q_mech"))
	v.apply(t, quest.Event{Character: char, Kind: quest.KindMechanic, Ref: "mech_a", RootEventID: "m:1", At: t0})
	v.apply(t, quest.Event{Character: char, Kind: quest.KindVisitRegion, Ref: "r1", RootEventID: "m:2", At: t0})
	if got := v.state(t, char, "q_mech"); got != "COMPLETABLE" {
		t.Fatalf("state %q, want COMPLETABLE", got)
	}
	slotFull(t, v.accept(t, char, "a2", "q_kill"), pb.QuestKind_QUEST_KIND_SIDE, 1)
}

func TestOnlyTheFirstEightQuestsArePinned(t *testing.T) {
	v := newEnvWith(t, withMechanicQuests(withLimits(map[string]any{"cap.side": int64(20)}), 10))
	for i := 1; i <= 10; i++ {
		ok(t, v.accept(t, char, fmt.Sprintf("a%d", i), fmt.Sprintf("q_m%02d", i)))
	}
	log, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Tracks) != 10 {
		t.Fatalf("%d tracks, want all 10 in the log", len(log.Tracks))
	}
	for i, tr := range log.Tracks {
		wantPinned := i < 8
		if tr.GetQuestId() != fmt.Sprintf("q_m%02d", i+1) || tr.GetTracked() != wantPinned ||
			tr.GetTrackOrder() != uint32(i+1) {
			t.Errorf("track %d: %v, want pinned=%v order %d", i, tr, wantPinned, i+1)
		}
	}
	// Unpinned quests keep accumulating.
	v.apply(t, quest.Event{Character: char, Kind: quest.KindMechanic, Ref: "mech_10", RootEventID: "m:10", At: t0})
	if p := v.progress(t, char, "q_m10", "o_m10"); p != 1 {
		t.Fatalf("progress of the unpinned quest %d, want 1", p)
	}
	log, err = v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	if got := objectiveOf(t, log, "q_m10", "o_m10").GetCurrent(); got != 1 || log.Tracks[9].GetTracked() {
		t.Fatalf("unpinned track shows %d, tracked=%v", got, log.Tracks[9].GetTracked())
	}
	// Abandoning a pinned quest moves the next one up into the bar.
	ok(t, v.abandon(t, char, "x1", "q_m01"))
	log, err = v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	for i, tr := range log.Tracks {
		if want := i < 8; tr.GetTracked() != want {
			t.Errorf("after abandon: track %d (%s) tracked=%v, want %v", i, tr.GetQuestId(), tr.GetTracked(), want)
		}
	}
}
