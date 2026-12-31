package main

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// A target that left the view before the refusal is filed by why it left.
func TestClassifyRejectByLeaveReason(t *testing.T) {
	cases := map[pb.LeaveReason]string{
		pb.LeaveReason_LEAVE_REASON_DIED:         rejectLeftDied,
		pb.LeaveReason_LEAVE_REASON_OUT_OF_RANGE: rejectLeftRange,
		pb.LeaveReason_LEAVE_REASON_DESPAWNED:    rejectLeftDespawned,
		pb.LeaveReason_LEAVE_REASON_LEFT_MAP:     rejectLeftMap,
	}
	for reason, want := range cases {
		s, c := rejectFixture()
		s.applyTick(&pb.WorldTickUpdate{Left: []*pb.EntityLeft{{EntityId: 21, Reason: reason}}}, 7)
		if got := classifyReject(c, s, safeLeft); got != want {
			t.Errorf("%v: got %q want %q", reason, got, want)
		}
	}
	s, c := rejectFixture()
	c.target = 999 // never seen
	if got := classifyReject(c, s, safeLeft); got != rejectNotInView {
		t.Errorf("never seen: %q", got)
	}
}

// The leave record is bounded and cleared when the entity re-enters.
func TestLeaveRecordBoundedAndCleared(t *testing.T) {
	s, _ := rejectFixture()
	for i := uint64(0); i < 3*maxLeftRecords; i++ {
		s.applyTick(&pb.WorldTickUpdate{Left: []*pb.EntityLeft{{EntityId: 1000 + i, Reason: pb.LeaveReason_LEAVE_REASON_DIED}}}, i)
	}
	if len(s.left) > maxLeftRecords {
		t.Fatalf("left records %d > %d", len(s.left), maxLeftRecords)
	}
	s.applyTick(&pb.WorldTickUpdate{Left: []*pb.EntityLeft{{EntityId: 21, Reason: pb.LeaveReason_LEAVE_REASON_OUT_OF_RANGE}}}, 1)
	s.applyTick(&pb.WorldTickUpdate{Entered: []*pb.EntityAppearance{{Ref: &pb.EntityRef{EntityId: 21}}}}, 2)
	if _, ok := s.left[21]; ok {
		t.Fatal("re-entered entity keeps its leave record")
	}
}
