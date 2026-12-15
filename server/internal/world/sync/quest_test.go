package sync_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-B13: the snapshot's SelfState.quests is the held quest log's tracks.
func TestSnapshotQuests(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	pl.Skills.Quests = port.QuestLog{Version: 3, Tracks: []*pb.QuestTrack{{QuestId: "mq101", Tracked: true, TrackOrder: 1,
		State: pb.QuestState_QUEST_STATE_ACTIVE}}}
	pl.Skills.QuestsLoaded = true
	w.step(nil, nil, nil)
	fr := w.dl.take("c1")
	if len(fr) == 0 {
		t.Fatal("no snapshot")
	}
	qs := fr[0].GetWorldSnapshot().GetSelf().GetQuests()
	if len(qs) != 1 || qs[0].GetQuestId() != "mq101" || qs[0].GetTrackOrder() != 1 {
		t.Fatalf("quests %v", qs)
	}
}
