package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

func stanceOf(list []*pb.EntityAppearance, id entity.ID) pb.GroundAreaStance {
	for _, a := range list {
		if a.GetRef().GetEntityId() == uint64(id) {
			return a.GetStance()
		}
	}
	return -1
}

// P2-C12: in the loop, each visible entity carries the stance hit.Stance
// gives the viewer — the other player FRIENDLY, the monster HOSTILE.
func TestSceneEntityStance(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	snap := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME)
	if got := stanceOf(snap.GetVisible(), r.peer.ID); got != pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY {
		t.Errorf("peer stance %v, want FRIENDLY", got)
	}
	if got := stanceOf(snap.GetVisible(), r.dummy.ID); got != pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE {
		t.Errorf("monster stance %v, want HOSTILE", got)
	}
}

// The generic relation hook (party join or leave; later attack modes, red
// name, guild): the viewers of a changed entity get its appearance again.
func TestSceneRelationChangedResends(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.tick()
	r.fr.take()
	r.sc.RelationChanged(r.peer.ID)
	r.tick()
	var got pb.GroundAreaStance = -1
	for _, u := range updates(r.fr.takeFor("c9")) {
		if s := stanceOf(u.GetEntered(), r.peer.ID); s >= 0 {
			got = s
		}
	}
	if got != pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY {
		t.Fatalf("after the relation change p9 got peer stance %v, want re-entered FRIENDLY", got)
	}
}
