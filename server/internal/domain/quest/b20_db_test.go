package quest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B20: landmark prerequisites (quests.prerequisite_landmark_ids) and
// acceptance on entering a landmark or region (quests.accept_trigger_*;
// 03_content/08 §2 SQ104, SQ107; 14 §4, §5 探索行). Fixture quests only.

// triggerConfig adds q_gate (accepted at npc_lu once lm_fox is
// discovered), q_auto (after q_main, accepted on entering lm_stone; its
// first objective visits lm_stone) and q_reg (accepted on entering r9).
func triggerConfig() source {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		with(questRow("q_gate", "SIDE", nil, "o_gate"), map[string]any{"accept_npc_id": "npc_lu",
			"prerequisite_landmark_ids": anys("lm_fox")}),
		with(questRow("q_auto", "SIDE", []string{"q_main"}, "o_auto_lm", "o_auto_m"),
			map[string]any{"accept_trigger_landmark_id": "lm_stone", "accept_sources": anys("LANDMARK_ENTER")}),
		with(questRow("q_reg", "SIDE", nil, "o_reg"),
			map[string]any{"accept_trigger_region_id": "r9", "accept_sources": anys("REGION_ENTER")}))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_gate", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_gate"}),
		objRow("o_auto_lm", "VISIT", 1, 1, map[string]any{"landmark_id": "lm_stone"}),
		objRow("o_auto_m", "MECHANIC", 1, 2, map[string]any{"mechanic_event_id": "mech_auto"}),
		objRow("o_reg", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_reg"}))
	return s
}

// discover writes c's permanent discovery of landmark lm (the world's
// landmark transaction, landmarkdb).
func (v *env) discover(t *testing.T, c int64, lm string) string {
	t.Helper()
	root := "landmark:" + itoa(c) + ":" + lm
	v.exec(t, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at, request_id,
		root_event_id, waystone) VALUES ($1, $2, 'w01', $3, $4, $4, false)`, c, lm, t0, root)
	return root
}

func itoa(n int64) string {
	b := []byte{}
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// enter records c's entry into landmark lm through the book, as the world
// does after the landmark transaction.
func (v *env) enter(t *testing.T, c int64, lm string) bool {
	t.Helper()
	changed, err := v.book.Record(context.Background(), quest.Event{Character: c, Kind: quest.KindVisitLandmark,
		Ref: lm, MapID: "w01", RootEventID: "landmark:" + itoa(c) + ":" + lm})
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func (v *env) instances(t *testing.T, c int64, questID string) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM quest_instances WHERE character_id = $1 AND quest_id = $2`, c, questID)
}

func offered(t *testing.T, v *env, c int64, questID string) bool {
	t.Helper()
	log, err := v.book.Log(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(log.Offers, func(o quest.Offer) bool {
		return o.NPC == "npc_lu" && o.Entry.GetQuestId() == questID &&
			o.Entry.GetState() == pb.QuestState_QUEST_STATE_AVAILABLE
	})
}

func TestEnteringTheTriggerLandmarkAcceptsOnce(t *testing.T) {
	v := newEnvWith(t, triggerConfig())
	v.complete(t, char, "q_main")
	if got := v.states(t, char)["q_auto"]; got != quest.Triggerable {
		t.Fatalf("q_auto %s before the entry, want TRIGGERABLE", got)
	}
	v.discover(t, char, "lm_stone")
	if !v.enter(t, char, "lm_stone") {
		t.Fatal("entry changed nothing")
	}
	if got := v.state(t, char, "q_auto"); got != "ACTIVE" {
		t.Fatalf("q_auto %q after the entry, want ACTIVE", got)
	}
	// Accepted with the landmark that triggered it already counted.
	if p := v.progress(t, char, "q_auto", "o_auto_lm"); p != 1 {
		t.Fatalf("trigger landmark progress %d, want 1", p)
	}
	want := quest.AutoAcceptRequestID(char, "q_auto", 1)
	if got := v.str(t, `SELECT accept_request_id FROM quest_instances WHERE character_id = $1 AND quest_id = 'q_auto'`,
		char); got != want {
		t.Fatalf("accept request %q, want %q", got, want)
	}
	if v.enter(t, char, "lm_stone") || v.instances(t, char, "q_auto") != 1 {
		t.Fatalf("second entry: %d instances", v.instances(t, char, "q_auto"))
	}
	if n := len(v.events.named(quest.EventAccepted)); n != 1 {
		t.Fatalf("%d accepted events, want 1", n)
	}
}

func TestTriggerWithoutTheDiscoveryAcceptsNothing(t *testing.T) {
	v := newEnvWith(t, triggerConfig())
	v.complete(t, char, "q_main")
	v.enter(t, char, "lm_stone") // no committed discovery behind the event
	if n := v.instances(t, char, "q_auto"); n != 0 {
		t.Fatalf("%d instances without a discovery", n)
	}
}

func TestTriggerWaitsForThePrerequisites(t *testing.T) {
	v := newEnvWith(t, triggerConfig())
	v.discover(t, char, "lm_stone")
	v.enter(t, char, "lm_stone")
	if n := v.instances(t, char, "q_auto"); n != 0 {
		t.Fatalf("accepted before q_main: %d instances", n)
	}
	if got := v.states(t, char)["q_auto"]; got != quest.Hidden {
		t.Fatalf("q_auto %s, want HIDDEN", got)
	}
	v.complete(t, char, "q_main")
	if !v.enter(t, char, "lm_stone") || v.state(t, char, "q_auto") != "ACTIVE" {
		t.Fatalf("entry after q_main: state %q", v.state(t, char, "q_auto"))
	}
}

func TestTriggerAtTheCapWaitsForTheNextEntry(t *testing.T) {
	v := newEnvWith(t, with2(triggerConfig(), map[string]any{"cap.side": int64(1)}))
	v.complete(t, char, "q_main")
	ok(t, v.accept(t, char, "a1", "q_kill"))
	v.discover(t, char, "lm_stone")
	if v.enter(t, char, "lm_stone") {
		t.Fatal("entry at the cap changed the log")
	}
	if n := v.instances(t, char, "q_auto"); n != 0 {
		t.Fatalf("accepted at the cap: %d instances", n)
	}
	// Nothing stored under the derived request: the next entry runs again.
	if n := v.int(t, `SELECT count(*) FROM asset_requests WHERE character_id = $1 AND request_id = $2`, char,
		quest.AutoAcceptRequestID(char, "q_auto", 1)); n != 0 {
		t.Fatalf("%d stored results for the refused trigger", n)
	}
	ok(t, v.abandon(t, char, "x1", "q_kill"))
	if !v.enter(t, char, "lm_stone") || v.state(t, char, "q_auto") != "ACTIVE" {
		t.Fatalf("entry after the slot freed: state %q", v.state(t, char, "q_auto"))
	}
}

func TestAbandonedTriggeredQuestIsAcceptedAgainOnEntry(t *testing.T) {
	v := newEnvWith(t, triggerConfig())
	v.complete(t, char, "q_main")
	v.discover(t, char, "lm_stone")
	v.enter(t, char, "lm_stone")
	ok(t, v.abandon(t, char, "x1", "q_auto"))
	if !v.enter(t, char, "lm_stone") || v.instances(t, char, "q_auto") != 2 {
		t.Fatalf("re-entry after abandon: %d instances", v.instances(t, char, "q_auto"))
	}
	if got := v.str(t, `SELECT accept_request_id FROM quest_instances WHERE character_id = $1 AND quest_id = 'q_auto'
		AND attempt = 2`, char); got != quest.AutoAcceptRequestID(char, "q_auto", 2) {
		t.Fatalf("second attempt request %q", got)
	}
}

func TestPlayerCannotAcceptATriggeredQuest(t *testing.T) {
	v := newEnvWith(t, triggerConfig())
	v.complete(t, char, "q_main")
	v.discover(t, char, "lm_stone")
	refused(t, v.accept(t, char, "a1", "q_auto"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
}

func TestEnteringTheTriggerRegionAccepts(t *testing.T) {
	v := newEnvWith(t, triggerConfig())
	changed, err := v.book.Record(context.Background(), quest.Event{Character: char, Kind: quest.KindVisitRegion,
		Ref: "r9", RootEventID: "region:11:r9:1"})
	if err != nil || !changed {
		t.Fatalf("region entry: changed %v, error %v", changed, err)
	}
	if got := v.state(t, char, "q_reg"); got != "ACTIVE" {
		t.Fatalf("q_reg %q", got)
	}
}

func TestLandmarkPrerequisiteGatesTheMenuAndTheAccept(t *testing.T) {
	v := newEnvWith(t, triggerConfig())
	if offered(t, v, char, "q_gate") {
		t.Fatal("q_gate offered before lm_fox is discovered")
	}
	if got := v.states(t, char)["q_gate"]; got != quest.Hidden {
		t.Fatalf("q_gate %s, want HIDDEN", got)
	}
	refused(t, v.accept(t, char, "a1", "q_gate"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
	v.discover(t, char, "lm_fox")
	if !offered(t, v, char, "q_gate") {
		t.Fatal("q_gate not offered after the discovery")
	}
	ok(t, v.accept(t, char, "a2", "q_gate"))
	// Another character's discovery does not open it.
	refused(t, v.accept(t, other, "a3", "q_gate"), pb.ErrorCode_ERROR_CODE_QUEST_NOT_AVAILABLE)
}

// with2 is s with the limits overridden.
func with2(s source, over map[string]any) source {
	l := limits()
	for k, val := range over {
		l[k] = val
	}
	s[limitsKey] = []map[string]any{l}
	return s
}
