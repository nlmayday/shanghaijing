package world

import (
	"runtime"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-395: the end of a handoff (a recall's landing, a cross-map handoff's
// failure) the full task queue refuses is not lost for good: the source
// loop asks again after asset_tx.loop_outcome_timeout_ms and the world
// hands it the outcome the position transaction settled.

// fillQueue fills in's task queue until zone.Exec refuses (any goroutine).
func fillQueue(in *instance) {
	for range 1 << 20 {
		if in.z.Exec(func(zone.Tick) {}) != nil {
			return
		}
	}
}

// queueGate is a relocator hook that, on the first relocation of reason,
// signals filled and holds the relocation until the test filled the
// loop's task queue (fillAndRelease): the outcome then meets a full queue.
type queueGate struct {
	once    sync.Once
	reason  pb.MapTransferReason
	filled  chan struct{}
	release chan struct{}
}

func newQueueGate(reason pb.MapTransferReason) *queueGate {
	return &queueGate{reason: reason, filled: make(chan struct{}), release: make(chan struct{})}
}

func (g *queueGate) hook(rel port.Relocation) {
	if rel.Reason == g.reason && !rel.Compensation {
		g.once.Do(func() { close(g.filled); <-g.release })
	}
}

// fillAndRelease fills in's queue (no loop steps from here on) and lets
// the held relocation answer.
func (g *queueGate) fillAndRelease(in *instance) {
	fillQueue(in)
	close(g.release)
}

// stepUntil steps the loops until c is closed (at most n steps). Before
// each step the goroutine being waited on gets a moment of real time: the
// step budget is game time, and under CPU load the other goroutine may
// not have been scheduled yet when a bare loop has spent all n steps.
func (h *harness) stepUntil(c chan struct{}, n int) {
	h.t.Helper()
	for range n {
		select {
		case <-c:
			return
		case <-time.After(time.Millisecond):
			h.step()
		}
	}
	h.t.Fatal("never signalled")
}

// lostAll is every outcome the service counted lost.
func (h *harness) lostAll() int64 {
	m := h.s.Metrics()
	return m.AssetOutcomesLost + m.NoticesLost
}

// awaitLost waits, without stepping, until the service counted n lost
// outcomes (a hang bound, not a timing assumption).
func (h *harness) awaitLost(n int64) {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for h.lostAll() < n {
		if time.Now().After(deadline) {
			h.t.Fatalf("lost outcomes %+v, want %d", h.s.Metrics(), n)
		}
		runtime.Gosched()
	}
}

// healedWithin steps until character 9 on m no longer hands off, at most
// n steps; it reports whether it did.
func (h *harness) healedWithin(m port.MapID, n int) bool {
	for range n {
		if e, ok := h.playerOn(m, 9); ok && !e.Handoff {
			return true
		}
		h.step()
	}
	return false
}

// strandExit walks character 9 into the city exit with the position
// transaction refused and the end of the handoff lost to a full queue;
// the player is left handing off on the city.
func strandExit(t *testing.T) *handoffRig {
	t.Helper()
	r := handoffHarness(t)
	src := r.s.instances[cityMap]
	g := newQueueGate(pb.MapTransferReason_MAP_TRANSFER_REASON_REGION_EXIT)
	r.reloc.hook = g.hook
	r.reloc.fail = port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "database down")
	r.placeAt(cityMap, 9, cityGate)
	r.stepUntil(g.filled, 400)
	g.fillAndRelease(src)
	r.awaitLost(1)
	r.step() // the queued no-ops run; the end is gone
	if e, ok := r.playerOn(cityMap, 9); !ok || !e.Handoff {
		t.Fatalf("player %v handoff %v: the lost end did not strand it", ok, e.Handoff)
	}
	r.dl.take("c-9")
	return r
}

// A cross-map handoff refused by the position transaction whose end the
// full queue refused: the player stays stuck until the outcome wait, then
// the loop asks again and the world hands it the refusal: it stays on the
// source map (the database never moved it), free, told the code once.
func TestLostHandoffEndHealsAfterWait(t *testing.T) {
	r := strandExit(t)
	wait := int(r.rt.outcomeWait) / 50
	if !r.healedWithin(cityMap, wait+100) {
		t.Fatal("player still handing off after the outcome wait")
	}
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %s, want the source map", got)
	}
	r.steps(wait + 20) // a second wait: nothing more is asked or told
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("told %v, want UNAVAILABLE once", codes)
	}
	if n := len(r.reloc.list()); n != 1 {
		t.Fatalf("%d position transactions, want the one refused", n)
	}
}

// A handoff whose run is still going is not answered: the player is never
// put back while the database may still move it.
func TestRunningHandoffNotAnswered(t *testing.T) {
	r := strandExit(t)
	in := r.s.instances[cityMap]
	e, _ := r.playerOn(cityMap, 9)
	q := scene.HandoffQuery{Character: 9, Exit: scene.ExitRequest{Character: 9, ID: e.HandoffID}}
	r.s.runBegin(9, exitRunKey(in, e.HandoffID)) // as if its goroutine still ran
	r.s.resolveHandoff(in, q)
	r.steps(3)
	if e, _ := r.playerOn(cityMap, 9); !e.Handoff {
		t.Fatal("a running handoff was ended")
	}
	if n := len(r.reloc.list()); n != 1 {
		t.Fatalf("%d position transactions, want only the refused one", n)
	}
}

// Last resort, no run known: the rollback (compensation, same request ID
// plus :rollback) commits first, then the player is put back and told
// TIMEOUT ("传送超时已复原").
func TestUnknownHandoffRolledBackThenRestored(t *testing.T) {
	r := strandExit(t)
	r.reloc.mu.Lock()
	r.reloc.fail, r.reloc.hook = nil, nil
	r.reloc.mu.Unlock()
	r.s.runForget(9)
	wait := int(r.rt.outcomeWait) / 50
	if !r.healedWithin(cityMap, wait+100) {
		t.Fatal("player still handing off after the outcome wait")
	}
	calls := r.reloc.list()
	if len(calls) != 2 || !calls[1].Compensation || calls[1].RequestID != calls[0].RequestID+rollbackSuffix ||
		calls[1].To != cityMap {
		t.Fatalf("position transactions %+v, want the refused one then its rollback", calls)
	}
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_TIMEOUT {
		t.Fatalf("told %v, want TIMEOUT once", codes)
	}
}

// A recall whose landing committed but whose landing notice the full
// queue refused: after the outcome wait the player lands where the
// database put it, without a second position transaction.
func TestLostRecallLandingCompletesByFact(t *testing.T) {
	r := travelHarness(t)
	r.toMarsh()
	in := r.s.instances[marshMap]
	r.placeAt(marshMap, 9, geom.Pt{X: 45_000, Y: 50_000})
	g := newQueueGate(pb.MapTransferReason_MAP_TRANSFER_REASON_RECALL)
	r.reloc.hook = g.hook
	before := len(r.reloc.list())
	lost := r.lostAll()
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	r.stepUntil(g.filled, 1000)
	g.fillAndRelease(in)
	r.awaitLost(lost + 1)
	r.step()
	if e, ok := r.playerOn(marshMap, 9); !ok || !e.Handoff || e.Move.Pos() == marshRespawn {
		t.Fatalf("player %v handoff %v at %v: the lost landing did not strand it", ok, e.Handoff, e.Move.Pos())
	}
	wait := int(r.rt.outcomeWait) / 50
	if !r.healedWithin(marshMap, wait+100) {
		t.Fatal("player still handing off after the outcome wait")
	}
	if e, _ := r.playerOn(marshMap, 9); e.Move.Pos() != marshRespawn {
		t.Fatalf("landed at %v, want the committed %v", e.Move.Pos(), marshRespawn)
	}
	if calls := r.reloc.list()[before:]; len(calls) != 1 {
		t.Fatalf("position transactions %+v, want the one committed", calls)
	}
}
