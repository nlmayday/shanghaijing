package quest_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Manual pinning (P2-B13c; 02_requirements/14 §3 表下“玩家可手动置顶”;
// ordering per ISS-326).

func wantTracks(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("tracks\n got %v\nwant %v", got, want)
	}
}

func TestPinOrderComesFirstInThePlayersOrder(t *testing.T) {
	s := withTypedQuest(testConfig(), "q_tut", "TUTORIAL")
	v := newEnvWith(t, s)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_main"))
	ok(t, v.accept(t, char, "a3", "q_mech"))
	ok(t, v.accept(t, char, "a4", "q_tut"))
	ok(t, v.pin(t, char, "p1", "q_mech", "q_kill"))
	// Manual pins first in the player's order, then tutorial and main, then acceptance order.
	wantTracks(t, v.tracks(t, char), "q_mech:1:true:true", "q_kill:2:true:true", "q_tut:3:true:false",
		"q_main:4:true:false")
	// The list replaces the previous one; an empty list clears it.
	ok(t, v.pin(t, char, "p2", "q_main"))
	wantTracks(t, v.tracks(t, char), "q_main:1:true:true", "q_tut:2:true:false", "q_kill:3:true:false",
		"q_mech:4:true:false")
	ok(t, v.pin(t, char, "p3"))
	wantTracks(t, v.tracks(t, char), "q_tut:1:true:false", "q_main:2:true:false", "q_kill:3:true:false",
		"q_mech:4:true:false")
	// Another character's pins are its own.
	wantTracks(t, v.tracks(t, other))
}

func TestPinRefusedOverTheCapLeavesTheOrder(t *testing.T) {
	v := newEnvWith(t, withMechanicQuests(withLimits(map[string]any{"cap.side": int64(20),
		"hud_pin_max": int64(3)}), 4))
	for i := 1; i <= 4; i++ {
		ok(t, v.accept(t, char, fmt.Sprintf("a%d", i), fmt.Sprintf("q_m%02d", i)))
	}
	ok(t, v.pin(t, char, "p1", "q_m04"))
	before := v.tracks(t, char)
	refused(t, v.pin(t, char, "p2", "q_m01", "q_m02", "q_m03", "q_m04"), pb.ErrorCode_ERROR_CODE_QUEST_PIN_INVALID)
	wantTracks(t, v.tracks(t, char), before...)
	wantTracks(t, before, "q_m04:1:true:true", "q_m01:2:true:false", "q_m02:3:true:false", "q_m03:4:false:false")
	// Exactly the cap is accepted.
	ok(t, v.pin(t, char, "p3", "q_m03", "q_m02", "q_m01"))
	wantTracks(t, v.tracks(t, char), "q_m03:1:true:true", "q_m02:2:true:true", "q_m01:3:true:true",
		"q_m04:4:false:false")
}

func TestPinRefusesQuestsThatAreNotTheCharactersLiveBarQuests(t *testing.T) {
	s := withTypedQuest(testConfig(), "q_event", "WORLD_EVENT")
	v := newEnvWith(t, s)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_event"))
	ok(t, v.accept(t, other, "b1", "q_mech"))
	ok(t, v.pin(t, char, "p0", "q_kill"))
	for name, ids := range map[string][]string{
		"world event (takes no place on the quest bar)": {"q_event"},
		"not accepted":                 {"q_mech"},
		"not configured":               {"q_nope"},
		"twice":                        {"q_kill", "q_kill"},
		"empty id":                     {""},
		"live bar quest + world event": {"q_kill", "q_event"},
	} {
		refused(t, v.pin(t, char, "p-"+name, ids...), pb.ErrorCode_ERROR_CODE_QUEST_PIN_INVALID)
	}
	wantTracks(t, v.tracks(t, char), "q_kill:1:true:true", "q_event:0:false:false")
}

func TestPinIsIdempotentByRequestID(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_mech"))
	body := &pb.AssetCommand{RequestId: "p1", Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_PIN_SET,
		Body: &pb.AssetCommand_QuestPinSet{QuestPinSet: &pb.QuestPinSet{QuestIds: []string{"q_mech"}}}}
	ok(t, v.reply(t, char, body).Result)
	ok(t, v.pin(t, char, "p2", "q_kill"))
	again := v.reply(t, char, body)
	if !again.Replayed {
		t.Fatal("resend was executed again")
	}
	ok(t, again.Result)
	wantTracks(t, v.tracks(t, char), "q_kill:1:true:true", "q_mech:2:true:false")
	// The same request_id with another list is REQUEST_ID_REUSED.
	r := v.pin(t, char, "p1", "q_kill", "q_mech")
	if r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED {
		t.Fatalf("reused request_id: %s %s", r.GetResult(), r.GetErrorCode())
	}
}

func TestPinsPersistPerCharacterAndRaiseTheLogVersion(t *testing.T) {
	v := newEnv(t)
	ok(t, v.accept(t, char, "a1", "q_kill"))
	ok(t, v.accept(t, char, "a2", "q_mech"))
	log, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	ok(t, v.pin(t, char, "p1", "q_mech"))
	// A fresh book (the next login reads the log anew) sees the stored order.
	book, err := quest.NewBook(quest.BookDeps{Pool: v.f.Pool, Rules: v.rules, Clock: v.clk,
		Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	after, err := book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	wantTracks(t, trackLines(after), "q_mech:1:true:true", "q_kill:2:true:false")
	// The world applies only a newer log: a pin change must raise the version.
	if after.Version <= log.Version {
		t.Fatalf("log version %d after pinning, was %d", after.Version, log.Version)
	}
	// Only the pin order is stored, as instance IDs of the character.
	if n := v.int(t, `SELECT count(*) FROM quest_pins p JOIN quest_instances i
		ON i.quest_instance_id = ANY(p.quest_instance_ids) WHERE p.character_id = $1 AND i.quest_id = 'q_mech'`,
		char); n != 1 {
		t.Fatalf("stored pins naming q_mech: %d", n)
	}
}

func TestCompletedOrAbandonedQuestsLeaveThePins(t *testing.T) {
	v := newEnvWith(t, withMechanicQuests(withLimits(map[string]any{"cap.side": int64(20)}), 3))
	for i := 1; i <= 3; i++ {
		ok(t, v.accept(t, char, fmt.Sprintf("a%d", i), fmt.Sprintf("q_m%02d", i)))
	}
	ok(t, v.pin(t, char, "p1", "q_m03", "q_m02", "q_m01"))
	ok(t, v.abandon(t, char, "x1", "q_m02"))
	wantTracks(t, v.tracks(t, char), "q_m03:1:true:true", "q_m01:2:true:true")
	// Re-accepting is a new instance: it comes back unpinned.
	ok(t, v.accept(t, char, "a4", "q_m02"))
	wantTracks(t, v.tracks(t, char), "q_m03:1:true:true", "q_m01:2:true:true", "q_m02:3:true:false")
	v.exec(t, `UPDATE quest_instances SET state = 'COMPLETED', completed_at = $2, version = version + 1
		WHERE character_id = $1 AND quest_id = 'q_m03' AND state = 'ACTIVE'`, char, t0)
	wantTracks(t, v.tracks(t, char), "q_m01:1:true:true", "q_m02:2:true:false")
	// A list naming a finished quest is refused; pinning the live ones works.
	refused(t, v.pin(t, char, "p2", "q_m03"), pb.ErrorCode_ERROR_CODE_QUEST_PIN_INVALID)
	ok(t, v.pin(t, char, "p3", "q_m02", "q_m01"))
	wantTracks(t, v.tracks(t, char), "q_m02:1:true:true", "q_m01:2:true:true")
}

func TestMainQuestKeepsAHUDPlaceWhenEveryPlaceIsPinned(t *testing.T) {
	v := newEnvWith(t, withMechanicQuests(withLimits(map[string]any{"cap.side": int64(20)}), 8))
	for i := 1; i <= 8; i++ {
		ok(t, v.accept(t, char, fmt.Sprintf("a%d", i), fmt.Sprintf("q_m%02d", i)))
	}
	ok(t, v.accept(t, char, "a-main", "q_main"))
	var ids []string
	for i := 8; i >= 1; i-- {
		ids = append(ids, fmt.Sprintf("q_m%02d", i))
	}
	ok(t, v.pin(t, char, "p1", ids...))
	// The main quest takes the last manual pin's HUD place; that quest keeps its mark.
	wantTracks(t, v.tracks(t, char), "q_m08:1:true:true", "q_m07:2:true:true", "q_m06:3:true:true",
		"q_m05:4:true:true", "q_m04:5:true:true", "q_m03:6:true:true", "q_m02:7:true:true", "q_main:8:true:false",
		"q_m01:9:false:true")
	// When the main quest ends, the displaced pin returns to the HUD.
	v.exec(t, `UPDATE quest_instances SET state = 'COMPLETED', completed_at = $2, version = version + 1
		WHERE character_id = $1 AND quest_id = 'q_main' AND state = 'ACTIVE'`, char, t0)
	wantTracks(t, v.tracks(t, char), "q_m08:1:true:true", "q_m07:2:true:true", "q_m06:3:true:true",
		"q_m05:4:true:true", "q_m04:5:true:true", "q_m03:6:true:true", "q_m02:7:true:true", "q_m01:8:true:true")
}

func TestPinnedMainQuestNeedsNoReservedPlace(t *testing.T) {
	v := newEnvWith(t, withMechanicQuests(withLimits(map[string]any{"cap.side": int64(20)}), 8))
	for i := 1; i <= 8; i++ {
		ok(t, v.accept(t, char, fmt.Sprintf("a%d", i), fmt.Sprintf("q_m%02d", i)))
	}
	ok(t, v.accept(t, char, "a-main", "q_main"))
	ok(t, v.pin(t, char, "p1", "q_main", "q_m01", "q_m02", "q_m03", "q_m04", "q_m05", "q_m06", "q_m07"))
	wantTracks(t, v.tracks(t, char), "q_main:1:true:true", "q_m01:2:true:true", "q_m02:3:true:true",
		"q_m03:4:true:true", "q_m04:5:true:true", "q_m05:6:true:true", "q_m06:7:true:true", "q_m07:8:true:true",
		"q_m08:9:false:false")
}
