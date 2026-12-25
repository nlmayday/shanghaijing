package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-S07f 补 (前端 P2-C17): the tracker update carries the hand-in NPC and
// its stand while the quest is ACTIVE and again when it turns COMPLETABLE.
func TestTrackerUpdateCarriesTheSubmitStand(t *testing.T) {
	q := newQuestRig(t)
	withStand := func(st pb.QuestState) *pb.QuestTrack {
		tr := track("mq102", 0)
		tr.State, tr.SubmitNpcId, tr.SubmitMapId = st, "npc_wl_02", "w01"
		tr.SubmitPosition = &pb.Vec2{XMm: 35_000, YMm: 42_500}
		return tr
	}
	for v, st := range []pb.QuestState{pb.QuestState_QUEST_STATE_ACTIVE, pb.QuestState_QUEST_STATE_COMPLETABLE} {
		q.sc.QuestsLoaded(q.now(), 9, port.QuestLog{Version: int64(v + 2), Tracks: []*pb.QuestTrack{withStand(st)}}, nil)
		ups := trackerUpdates(q.tick())
		if len(ups) != 1 || len(ups[0].GetUpserts()) != 1 {
			t.Fatalf("%v: updates %v", st, ups)
		}
		got := ups[0].GetUpserts()[0]
		if got.GetState() != st || got.GetSubmitNpcId() != "npc_wl_02" || got.GetSubmitMapId() != "w01" ||
			got.GetSubmitPosition().GetXMm() != 35_000 || got.GetSubmitPosition().GetYMm() != 42_500 {
			t.Fatalf("%v: upsert %v", st, got)
		}
	}
}
