package world

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

const laterChar port.CharacterID = 702

// visibleIn reports whether entity id is among the snapshot's visible
// entities.
func visibleIn(snap *pb.WorldSnapshot, id uint64) bool {
	for _, a := range snap.GetVisible() {
		if a.GetRef().GetEntityId() == id {
			return true
		}
	}
	return false
}

// enteredIn reports whether any tick update in frames enters id.
func enteredIn(frames []*pb.Envelope, id uint64) bool {
	for _, f := range frames {
		for _, a := range f.GetWorldTickUpdate().GetEntered() {
			if a.GetRef().GetEntityId() == id {
				return true
			}
		}
	}
	return false
}

// A character joining next to a standing one gets it in its join reply
// snapshot (the reply may reach the client after the first tick update,
// which the client drops before it has a snapshot), and the sync phase
// does not enter it a second time; the one already in sees the newcomer
// enter (D12 play test: the later player saw only itself).
func TestJoinSnapshotHoldsEntitiesAlreadyInView(t *testing.T) {
	h := newHarness(t, newMemStore(), epoch)
	first, err := h.join(char, "c1")
	if err != nil {
		t.Fatal(err)
	}
	h.steps(3)
	h.dl.take("c1")
	firstID := first.Snapshot.GetSelf().GetEntityId()
	later, err := h.join(laterChar, "c2")
	if err != nil {
		t.Fatal(err)
	}
	laterID := later.Snapshot.GetSelf().GetEntityId()
	if !visibleIn(later.Snapshot, firstID) {
		t.Fatalf("join snapshot of the later player lacks the standing player %d: %v", firstID, later.Snapshot.GetVisible())
	}
	h.steps(3)
	if enteredIn(h.dl.take("c2"), firstID) {
		t.Error("the standing player entered the later player's view again after the join snapshot")
	}
	if !enteredIn(h.dl.take("c1"), laterID) {
		t.Error("the first player never saw the later player enter")
	}
}

// movesOf reports whether any tick update in frames moves id.
func movesOf(frames []*pb.Envelope, id uint64) bool {
	for _, f := range frames {
		for _, m := range f.GetWorldTickUpdate().GetMoves() {
			if m.GetEntityId() == id {
				return true
			}
		}
	}
	return false
}

// A character joining next to a walking one gets it in the join snapshot
// as walking and then follows its moves.
func TestJoinSnapshotHoldsWalkingEntity(t *testing.T) {
	h := newHarness(t, newMemStore(), epoch)
	first, err := h.join(char, "c1")
	if err != nil {
		t.Fatal(err)
	}
	firstID := first.Snapshot.GetSelf().GetEntityId()
	if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: &pb.Envelope{Payload: &pb.Envelope_MoveIntent{
		MoveIntent: &pb.MoveIntent{Seq: 1, Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}},
			ReportedPosition: first.Snapshot.GetSelf().GetPosition()}}}}); err != nil {
		t.Fatal(err)
	}
	h.steps(3)
	later, err := h.join(laterChar, "c2")
	if err != nil {
		t.Fatal(err)
	}
	var seen *pb.EntityAppearance
	for _, a := range later.Snapshot.GetVisible() {
		if a.GetRef().GetEntityId() == firstID {
			seen = a
		}
	}
	if seen == nil || seen.GetMove().GetState() != pb.MoveState_MOVE_STATE_WALKING {
		t.Fatalf("join snapshot of the later player: walking player %d as %v", firstID, seen)
	}
	h.steps(3)
	if !movesOf(h.dl.take("c2"), firstID) {
		t.Error("the later player got no moves of the walking player")
	}
}

// The join reply carries the class's unlocked skills at the initial node
// with their display rows (P1-A09), so the skill area has buttons.
func TestJoinSnapshotCarriesSkills(t *testing.T) {
	h := newHarness(t, newMemStore(), epoch)
	res, err := h.join(char, "c1")
	if err != nil {
		t.Fatal(err)
	}
	self := res.Snapshot.GetSelf()
	if len(self.GetSkills()) == 0 || len(self.GetEquippedSkillIds()) == 0 {
		t.Fatalf("join snapshot skills %v equipped %v", self.GetSkills(), self.GetEquippedSkillIds())
	}
	ids := map[string]bool{}
	for _, sk := range self.GetSkills() {
		ids[sk.GetSkillId()] = true
	}
	if !ids[self.GetBasicAttackSkillId()] {
		t.Errorf("basic attack %q has no display row in %v", self.GetBasicAttackSkillId(), self.GetSkills())
	}
	for _, id := range self.GetEquippedSkillIds() {
		if !ids[id] {
			t.Errorf("equipped skill %q has no display row in %v", id, self.GetSkills())
		}
	}
}
