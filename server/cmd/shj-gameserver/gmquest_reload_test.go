package main

import (
	"context"
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type questReloads struct{ asked []port.CharacterID }

func (q *questReloads) ReloadQuests(_ context.Context, c port.CharacterID) bool {
	q.asked = append(q.asked, c)
	return true
}

// A GM quest jump reaches an online character's quest log at once (C16
// step 13: the NPC menu showed no "可交付" after a GM fill): one reload per
// committed jump, none for a replay or a refusal.
func TestGMQuestStateReloadsTheQuestLog(t *testing.T) {
	r := newChapterRig(t)
	if _, err := r.f.Pool.Exec(context.Background(), `UPDATE accounts SET is_test = true WHERE account_id = $1`, r.acct); err != nil {
		t.Fatal(err)
	}
	w := &questReloads{}
	qs := questStates{exec: r.k.exec, accounts: itemdb.New(r.f.Pool), pool: r.f.Pool, rules: r.k.quests, clk: r.clk, reload: w}
	by := port.GMCaller{SessionID: "s", Operator: "gm"}
	req := &pb.SetTestQuestStateRequest{CharacterId: fmt.Sprint(r.char), RequestId: "gm-q1", QuestId: "mq101", State: "ACTIVE"}
	for i := range 2 {
		if _, err := qs.SetTestQuestState(context.Background(), by, req); err != nil {
			t.Fatalf("jump %d: %v", i, err)
		}
	}
	bad := &pb.SetTestQuestStateRequest{CharacterId: fmt.Sprint(r.char), RequestId: "gm-q2", QuestId: "mq101", State: "COMPLETABLE"}
	if _, err := qs.SetTestQuestState(context.Background(), by, bad); err == nil {
		t.Fatal("filling a CHOICE objective by GM should be refused")
	}
	if len(w.asked) != 1 || w.asked[0] != port.CharacterID(r.char) {
		t.Fatalf("quest reloads %v, want one for %d", w.asked, r.char)
	}
}
