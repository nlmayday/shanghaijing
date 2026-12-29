package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-395: the end of a handoff (a recall's landing, a cross-map handoff's
// failure) comes back through zone.Exec and is lost when the task queue is
// full; the player would stay "handing off" until it reconnects. The loop
// asks the world again (HandoffStale) after asset_tx.loop_outcome_timeout_ms
// and keeps asking while the handoff waits; the outcome of an older
// handoff never ends a newer one.

// handoffWait is the fixture for asset_tx.loop_outcome_timeout_ms (20 ticks).
const handoffWait = 1000

type staleRecorder struct{ qs []scene.HandoffQuery }

func (s *staleRecorder) wire(reqs *[]scene.RecallRequest) func(*scene.Config) {
	return func(c *scene.Config) {
		c.RecallTo = func(q scene.RecallRequest) { *reqs = append(*reqs, q) }
		c.HandoffWait = handoffWait
		c.HandoffStale = func(q scene.HandoffQuery) { s.qs = append(s.qs, q) }
	}
}

// recallUntilWaiting starts a recall and runs ticks until its position
// transaction is handed out.
func recallUntilWaiting(t *testing.T, r *castRig, reqs *[]scene.RecallRequest, id string) scene.RecallRequest {
	t.Helper()
	n := len(*reqs)
	r.tick(recallStart(id))
	for range 400 {
		if len(*reqs) > n {
			return (*reqs)[n]
		}
		r.tick()
	}
	t.Fatalf("recall %s never handed out", id)
	return scene.RecallRequest{}
}

func ticksUntil(r *castRig, at int64) {
	for int64(r.at()) < at {
		r.tick()
	}
}

// A recall whose landing never came back is asked about again after the
// wait, not before, and again each wait while it waits; its outcome ends
// the asking.
func TestLostRecallLandingAskedAgain(t *testing.T) {
	var reqs []scene.RecallRequest
	rec := &staleRecorder{}
	r := newRecallRig(t, rec.wire(&reqs))
	q := recallUntilWaiting(t, r, &reqs, "rc1")
	sent := int64(r.at())
	ticksUntil(r, sent+handoffWait-100)
	if len(rec.qs) != 0 {
		t.Fatalf("asked before the wait: %+v", rec.qs)
	}
	ticksUntil(r, sent+handoffWait+100)
	if len(rec.qs) != 1 || !rec.qs[0].Recall || rec.qs[0].RecallReq.Channel != q.Channel || rec.qs[0].Character != 9 {
		t.Fatalf("lost landing not asked about once: %+v", rec.qs)
	}
	ticksUntil(r, sent+2*handoffWait+100)
	if len(rec.qs) != 2 {
		t.Fatalf("still waiting, not asked again: %d", len(rec.qs))
	}
	r.n++
	r.sc.RecallCommitted(zone.Tick{Seq: r.n, At: r.at()}, q, 0)
	r.tick()
	if r.pl.Handoff || r.pl.Move.Pos() != nearSpot.Center {
		t.Fatalf("landing not applied: handoff %v at %v", r.pl.Handoff, r.pl.Move.Pos())
	}
	ticksUntil(r, int64(r.at())+3*handoffWait)
	if len(rec.qs) != 2 {
		t.Fatalf("asked after the handoff ended: %d", len(rec.qs))
	}
}

// A late duplicate landing of an older recall neither lands nor frees a
// newer recall's wait; the newer one's own outcome does, once.
func TestLateRecallOutcomeAppliedOnce(t *testing.T) {
	var reqs []scene.RecallRequest
	rec := &staleRecorder{}
	r := newRecallRig(t, rec.wire(&reqs))
	q1 := recallUntilWaiting(t, r, &reqs, "rc1")
	r.n++
	r.sc.RecallCommitted(zone.Tick{Seq: r.n, At: r.at()}, q1, pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
	r.tick()
	if r.pl.Handoff {
		t.Fatal("first recall still waiting")
	}
	q2 := recallUntilWaiting(t, r, &reqs, "rc2")
	at := r.pl.Move.Pos()
	r.n++
	r.sc.RecallCommitted(zone.Tick{Seq: r.n, At: r.at()}, q1, 0) // late duplicate of the first
	r.tick()
	if !r.pl.Handoff || r.pl.Move.Pos() != at {
		t.Fatalf("an older recall's outcome ended the newer: handoff %v at %v", r.pl.Handoff, r.pl.Move.Pos())
	}
	r.fr.take()
	for range 2 {
		r.n++
		r.sc.RecallCommitted(zone.Tick{Seq: r.n, At: r.at()}, q2, pb.ErrorCode_ERROR_CODE_TIMEOUT)
	}
	r.tick()
	var told []pb.ErrorCode
	for _, env := range r.fr.takeFor("c9") {
		if e := env.GetError(); e != nil {
			told = append(told, e.GetCode())
		}
	}
	if r.pl.Handoff || r.pl.Move.Pos() != at || len(told) != 1 || told[0] != pb.ErrorCode_ERROR_CODE_TIMEOUT {
		t.Fatalf("restore: handoff %v at %v told %v", r.pl.Handoff, r.pl.Move.Pos(), told)
	}
}

// BenchmarkHandoffsOverdue is the death phase's scan of the waiting
// handoffs with one recall waiting, not yet due: no allocation (hot path).
func BenchmarkHandoffsOverdue(b *testing.B) {
	var reqs []scene.RecallRequest
	rec := &staleRecorder{}
	r := newRecallRig(&testing.T{}, rec.wire(&reqs))
	r.tick(recallStart("rc1"))
	for range 400 {
		if len(reqs) > 0 {
			break
		}
		r.tick()
	}
	now := int64(r.at())
	if r.sc.HandoffsOverdueForBench(now) != 1 {
		b.Fatal("no handoff waiting")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.sc.HandoffsOverdueForBench(now)
	}
}
