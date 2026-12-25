package quest_test

import (
	"context"
	"fmt"
	"testing"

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

func TestAcceptRefusedAtTheTypeCapAndFreedByAbandonOrCompletion(t *testing.T) {
	v := newEnvWith(t, withLimits(map[string]any{"cap.side": int64(2)}))
	v.complete(t, char, "q_main") // q_after becomes available
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_mech"))
	refused(t, v.accept(t, char, "a3", "q_after"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	if got := v.state(t, char, "q_after"); got != "" {
		t.Fatalf("refused accept left an instance in state %q", got)
	}
	// The cap is per character.
	ok(t, v.accept(t, other, "b1", "q_kill"))
	ok(t, v.accept(t, other, "b2", "q_mech"))

	// Abandoning frees the slot.
	ok(t, v.abandon(t, char, "x1", "q_kill"))
	ok(t, v.accept(t, char, "a4", "q_after"))
	refused(t, v.accept(t, char, "a5", "q_kill"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)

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
	refused(t, v.accept(t, char, "a2", "q_kill"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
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
