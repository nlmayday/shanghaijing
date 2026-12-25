package quest_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-S07f 补 (前端 P2-C17): every quest track names its hand-in NPC and
// that NPC's stand, resolved once at bind; a quest without a submit NPC,
// or whose NPC stands on no map, carries none of the three.

// submitConfig is testConfig with a quest handed in to a placed NPC and
// one handed in to an NPC that stands nowhere.
func submitConfig() source {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		with(questRow("q_sub", "SIDE", nil, "o_sub"), map[string]any{"accept_npc_id": "npc_lu",
			"submit_npc_id": "npc_lu"}),
		with(questRow("q_lost", "SIDE", nil, "o_lost"), map[string]any{"accept_npc_id": "npc_lu",
			"submit_npc_id": "npc_far"}))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_sub", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_sub"}),
		objRow("o_lost", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_lost"}))
	return s
}

// placeLu stands npc_lu on w01 at (26 m, 25 m); every other NPC nowhere.
func placeLu(npc string) (string, int64, int64, bool) {
	if npc == "npc_lu" {
		return "w01", 26_000, 25_000, true
	}
	return "", 0, 0, false
}

func submitRules(t *testing.T) quest.Rules {
	t.Helper()
	return bindTest(t, submitConfig()).WithSubmitStands(placeLu)
}

func TestSubmitStandsResolvedAtBind(t *testing.T) {
	r := submitRules(t)
	if got, ok := r.SubmitStand("q_sub"); !ok || got != (quest.Stand{NPC: "npc_lu", MapID: "w01", X: 26_000, Y: 25_000}) {
		t.Errorf("q_sub stand %+v %v", got, ok)
	}
	for _, id := range []string{"q_kill", "q_lost", "q_missing"} {
		if got, ok := r.SubmitStand(id); ok {
			t.Errorf("%s has a stand %+v", id, got)
		}
	}
	if _, ok := bindTest(t, submitConfig()).SubmitStand("q_sub"); ok {
		t.Error("stand without WithSubmitStands")
	}
}

func trackOf(t *testing.T, log quest.Log, questID string) *pb.QuestTrack {
	t.Helper()
	for _, tr := range log.Tracks {
		if tr.GetQuestId() == questID {
			return tr
		}
	}
	t.Fatalf("%s not in the log", questID)
	return nil
}

// The log's tracks carry the stand while ACTIVE and still once COMPLETABLE;
// q_kill (no submit NPC) and q_lost (NPC on no map) carry nothing.
func TestLogTracksCarryTheSubmitStand(t *testing.T) {
	v := newEnvRules(t, submitRules(t))
	ok(t, v.accept(t, char, "s1", "q_sub"))
	ok(t, v.accept(t, char, "s2", "q_lost"))
	ok(t, v.accept(t, char, "s3", "q_kill"))
	want := func(log quest.Log, st pb.QuestState) {
		t.Helper()
		tr := trackOf(t, log, "q_sub")
		if tr.GetState() != st || tr.GetSubmitNpcId() != "npc_lu" || tr.GetSubmitMapId() != "w01" ||
			tr.GetSubmitPosition().GetXMm() != 26_000 || tr.GetSubmitPosition().GetYMm() != 25_000 {
			t.Fatalf("q_sub track %v, want %v at npc_lu w01 (26000, 25000)", tr, st)
		}
		for _, id := range []string{"q_lost", "q_kill"} {
			if tr := trackOf(t, log, id); tr.GetSubmitNpcId() != "" || tr.GetSubmitMapId() != "" || tr.GetSubmitPosition() != nil {
				t.Fatalf("%s track carries a hand-in %v", id, tr)
			}
		}
	}
	log, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	want(log, pb.QuestState_QUEST_STATE_ACTIVE)
	v.apply(t, quest.Event{Character: char, Kind: quest.KindMechanic, Ref: "mech_sub", RootEventID: "m:sub"})
	if log, err = v.book.Log(context.Background(), char); err != nil {
		t.Fatal(err)
	}
	want(log, pb.QuestState_QUEST_STATE_COMPLETABLE)
}
