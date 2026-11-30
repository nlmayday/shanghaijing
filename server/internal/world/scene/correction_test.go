package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P1-A05: a correction carries the reason (PositionCorrection.reason), the
// authoritative position and facing, and last_accepted_seq (DEC-2026-120③).
func TestCorrectionMessages(t *testing.T) {
	r := newRig(t, flat{})
	reps := r.tick(r.stop(pt(start+20_000, start)))
	c := r.sc.Correction(reps[0])
	if c == nil || c.GetReason() != pb.CorrectionReason_CORRECTION_REASON_JUMP ||
		c.GetPosition().GetXMm() != start || c.GetPosition().GetYMm() != start || c.GetLastAcceptedSeq() != reps[0].Result.LastAccepted {
		t.Fatalf("jump correction %v for %+v", c, reps[0])
	}
	r = newRig(t, flat{})
	reps = r.tick(r.stop(pt(start, start+2000)))
	if c := r.sc.Correction(reps[0]); c == nil || c.GetReason() != pb.CorrectionReason_CORRECTION_REASON_DRIFT {
		t.Fatalf("drift correction %v for %+v", c, reps[0])
	}
	if len(r.ev.list) != 0 {
		t.Fatalf("a drift emitted %v", r.ev.list)
	}
	r = newRig(t, flat{})
	r.pl.Action = entity.ActionLocked
	r.seq++
	reps = r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: r.seq,
		Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 90_000}}}}})
	if c := r.sc.Correction(reps[0]); c == nil || c.GetReason() != pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED ||
		c.GetFacing() == nil {
		t.Fatalf("locked correction %v for %+v", c, reps[0])
	}
	r.pl.Action = entity.ActionFree
	reps = r.tick(r.stop(pt(start, start)))
	if c := r.sc.Correction(reps[0]); c != nil {
		t.Fatalf("correction %v for an accepted stop", c)
	}
}
