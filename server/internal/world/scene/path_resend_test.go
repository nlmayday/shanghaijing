package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// pathTo is a path MoveIntent to end, reporting at (ISS-312: while walking
// a clicked path the client re-sends it, with the remaining waypoints and
// its predicted position, at the direction mode's report interval).
func (r *rig) pathTo(end, at geom.Pt) *pb.Envelope {
	r.seq++
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: r.seq,
		Mode:             &pb.MoveIntent_Path{Path: &pb.MovePath{Waypoints: []*pb.Vec2{{XMm: int32(end.X), YMm: int32(end.Y)}}}},
		ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}
}

// ISS-312: a clicked 30 m straight walk re-sent every 200 ms with the same
// end is one motion: no movement rejection, and only the click itself may
// count as a turn (no lag-compensation record per re-send).
func TestScenePathResendSameEndIsNotATurn(t *testing.T) {
	r := newRig(t, flat{})
	end := pt(start+30_000, start)
	r.tick(r.pathTo(end, pt(start, start)))
	for i := 1; i < 6*20; i++ {
		if i%4 != 0 {
			r.tick()
			continue
		}
		// The client's prediction trails the server by one tick.
		at := r.pl.Move.Pos()
		reps := r.tick(r.pathTo(end, pt(at.X-250, at.Y)))
		if len(reps) != 1 || reps[0].Check.Rejected || reps[0].Check.Adopt {
			t.Fatalf("re-send %d at %v: %+v", i/4, at, reps)
		}
	}
	if n := len(r.ev.named("security.movement.rejected")); n != 0 {
		t.Fatalf("movement rejections %d, want 0", n)
	}
	if sig := r.ev.named("security.cheat.signal"); len(sig) != 0 {
		t.Fatalf("lag-compensation records for re-sends: %d", len(sig))
	}
	if r.pl.Move.Pos() != end {
		t.Fatalf("after 6 s at %v, want the path end %v", r.pl.Move.Pos(), end)
	}
}

// A path to a new end is a new click: it is a turn as before.
func TestScenePathNewEndIsATurn(t *testing.T) {
	r := newRig(t, flat{})
	r.tick(r.pathTo(pt(start+30_000, start), pt(start, start)))
	for i := 0; i < 19; i++ {
		r.tick()
	}
	at := r.pl.Move.Pos()
	reps := r.tick(r.pathTo(pt(at.X, at.Y+20_000), pt(at.X-1500, at.Y)))
	if len(reps) != 1 || !reps[0].Check.Adopt {
		t.Fatalf("new click: %+v", reps)
	}
}
