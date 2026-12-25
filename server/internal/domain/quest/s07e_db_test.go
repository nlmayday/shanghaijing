package quest_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// s07eConfig is testConfig with a node-gated quest, an objective hint and
// a submit dialogue (P2-S07e; ISS-333⑤⑥).
func s07eConfig() source {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		with(questRow("q_gate", "SIDE", nil, "o_gate"), map[string]any{"accept_npc_id": "npc_lu",
			"submit_npc_id": "npc_lu", "required_node": int64(3), "submit_dialogue_id": "dlg_2"}))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_gate", "MECHANIC", 1, 1, map[string]any{"mechanic_event_id": "mech_gate",
			"hint_key": "loc.dialogue.gate.hint"}))
	return s
}

func TestBindRulesReadsTheNodeGateHintAndSubmitDialogue(t *testing.T) {
	r := bindTest(t, s07eConfig())
	q, _ := r.Quest("q_gate")
	if q.RequiredNode != 3 || q.SubmitDialogue != "dlg_2" || q.Objectives[0].HintKey != "loc.dialogue.gate.hint" {
		t.Fatalf("q_gate %+v", q)
	}
	if k, _ := r.Quest("q_kill"); k.RequiredNode != 0 {
		t.Fatalf("q_kill required node %d", k.RequiredNode)
	}
	bad := s07eConfig()
	bad[quest.QuestsTable][len(bad[quest.QuestsTable])-1]["submit_dialogue_id"] = "dlg_missing"
	if _, err := quest.BindRules(bad); err == nil {
		t.Fatal("unknown submit dialogue bound")
	}
	bad = s07eConfig()
	bad[quest.QuestsTable][len(bad[quest.QuestsTable])-1]["required_node"] = int64(0)
	if _, err := quest.BindRules(bad); err == nil {
		t.Fatal("required_node 0 bound")
	}
}

// A quest with a required node is refused below it (QUEST_NODE_INSUFFICIENT)
// and leaves nothing behind; at the node it is accepted.
func TestAcceptRefusesBelowTheRequiredNode(t *testing.T) {
	v := newEnvWith(t, s07eConfig())
	refused(t, v.accept(t, char, "g1", "q_gate"), pb.ErrorCode_ERROR_CODE_QUEST_NODE_INSUFFICIENT)
	if n := v.int(t, `SELECT count(*) FROM quest_instances WHERE character_id = $1`, char); n != 0 {
		t.Fatalf("%d instances after the refusal", n)
	}
	v.exec(t, `INSERT INTO character_progress (character_id, realm_node, updated_at) VALUES ($1, 2, $2)`, char, t0)
	refused(t, v.accept(t, char, "g2", "q_gate"), pb.ErrorCode_ERROR_CODE_QUEST_NODE_INSUFFICIENT)
	v.exec(t, `UPDATE character_progress SET realm_node = 3 WHERE character_id = $1`, char)
	ok(t, v.accept(t, char, "g3", "q_gate"))
}

// The NPC menu entry carries the required node; the objective view carries
// its hint; a completable quest's entry carries the submit dialogue.
func TestLogCarriesHintNodeAndSubmitDialogue(t *testing.T) {
	v := newEnvWith(t, s07eConfig())
	log, err := v.book.Log(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	gate := offerOf(log, "q_gate", pb.QuestState_QUEST_STATE_AVAILABLE)
	if gate == nil || gate.Entry.GetRequiredNode() != 3 {
		t.Fatalf("q_gate offer %+v", gate)
	}
	v.exec(t, `INSERT INTO character_progress (character_id, realm_node, updated_at) VALUES ($1, 3, $2)`, char, t0)
	ok(t, v.accept(t, char, "g1", "q_gate"))
	if log, err = v.book.Log(context.Background(), char); err != nil {
		t.Fatal(err)
	}
	if o := objectiveOf(t, log, "q_gate", "o_gate"); o.GetHintKey() != "loc.dialogue.gate.hint" {
		t.Fatalf("hint %q", o.GetHintKey())
	}
	v.apply(t, quest.Event{Character: char, Kind: quest.KindMechanic, Ref: "mech_gate", RootEventID: "m:1"})
	if log, err = v.book.Log(context.Background(), char); err != nil {
		t.Fatal(err)
	}
	sub := offerOf(log, "q_gate", pb.QuestState_QUEST_STATE_COMPLETABLE)
	if sub == nil || sub.Entry.GetDialogue().GetDialogueId() != "dlg_2" || len(sub.Entry.GetDialogue().GetLines()) != 1 {
		t.Fatalf("completable offer %+v", sub)
	}
}

func offerOf(log quest.Log, questID string, st pb.QuestState) *quest.Offer {
	for i, o := range log.Offers {
		if o.Entry.GetQuestId() == questID && o.Entry.GetState() == st {
			return &log.Offers[i]
		}
	}
	return nil
}
