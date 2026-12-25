package sync_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-S07f 补 (前端 P2-C17): the snapshot's tracks keep the hand-in NPC
// and its stand as the quest log built them.
func TestSnapshotQuestsCarryTheSubmitStand(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	pl.Skills.Quests = port.QuestLog{Version: 3, Tracks: []*pb.QuestTrack{{QuestId: "mq102", Tracked: true,
		State: pb.QuestState_QUEST_STATE_COMPLETABLE, SubmitNpcId: "npc_wl_02", SubmitMapId: "w01",
		SubmitPosition: &pb.Vec2{XMm: 35_000, YMm: 42_500}}}}
	pl.Skills.QuestsLoaded = true
	w.step(nil, nil, nil)
	fr := w.dl.take("c1")
	if len(fr) == 0 {
		t.Fatal("no snapshot")
	}
	qs := fr[0].GetWorldSnapshot().GetSelf().GetQuests()
	if len(qs) != 1 || qs[0].GetSubmitNpcId() != "npc_wl_02" || qs[0].GetSubmitMapId() != "w01" ||
		qs[0].GetSubmitPosition().GetXMm() != 35_000 || qs[0].GetSubmitPosition().GetYMm() != 42_500 {
		t.Fatalf("quests %v", qs)
	}
}
