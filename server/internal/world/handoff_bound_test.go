package world

import (
	"context"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-395 补充: every handoff run (cross-map handoff, teleport, recall
// landing) ends within asset_tx.handoff_run_timeout_ms, whatever it waits
// on (a hung position transaction, a destination loop that never answers),
// and records its end, so the loop's asking again gets an answer.

// hangRelocator hangs the relocations hang picks until their context
// ends (signalling entered), and answers the others through inner.
type hangRelocator struct {
	inner   *fakeRelocator
	hang    func(port.Relocation) bool
	entered chan struct{}
}

func (h *hangRelocator) Relocate(ctx context.Context, r port.Relocation) (port.RelocationResult, error) {
	if h.hang(r) {
		select {
		case h.entered <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return port.RelocationResult{}, ctx.Err()
	}
	return h.inner.Relocate(ctx, r)
}

func forwardOf(reason pb.MapTransferReason) func(port.Relocation) bool {
	return func(r port.Relocation) bool { return r.Reason == reason && !r.Compensation }
}

// runDeadlines replaces the handoff run deadline with one the test ends
// (a signal, no wall clock): each run's cancel arrives on the channel.
func runDeadlines(s *Service) chan context.CancelFunc {
	c := make(chan context.CancelFunc, 8)
	s.handoffCtx = func(ctx context.Context) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(ctx)
		c <- cancel
		return ctx, cancel
	}
	return c
}

// stepMap runs only map m's loop for one tick interval.
func (h *harness) stepMap(m port.MapID) {
	h.clk.Advance(50 * time.Millisecond)
	h.s.instances[m].z.Pump()
}

// expectSnapshotAfterNotice checks that a client that heard
// MapTransferNotice (and shows its loading screen) later gets a MAP_CHANGE
// snapshot of map m, which ends the loading screen.
func expectSnapshotAfterNotice(t *testing.T, frames []*pb.Envelope, m port.MapID) {
	t.Helper()
	notice, snap := -1, -1
	for i, env := range frames {
		if env.GetMapTransferNotice() != nil && notice < 0 {
			notice = i
		}
		if s := env.GetWorldSnapshot(); s != nil && s.GetReason() == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE &&
			s.GetMapId() == string(m) && notice >= 0 && i > notice {
			snap = i
		}
	}
	if notice < 0 || snap < 0 {
		t.Fatalf("notice at %d, %s MAP_CHANGE snapshot at %d: the client would stay on its loading screen", notice, m, snap)
	}
}

func recv[T any](t *testing.T, c chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second): // a hang bound, not a timing assumption
		t.Fatalf("%s never came", what)
		var zero T
		return zero
	}
}

// A region exit whose position transaction hangs: at the run deadline the
// run ends (the possibly committed position is rolled back), records its
// end and frees the player on the source map with WORLD_BUSY.
func TestHandoffRunEndsWhenRelocatorHangs(t *testing.T) {
	entered := make(chan struct{}, 1)
	r := handoffHarnessDeps(t, Options{}, nil, func(d *Deps) {
		d.Relocator = &hangRelocator{inner: d.Relocator.(*fakeRelocator), entered: entered,
			hang: forwardOf(pb.MapTransferReason_MAP_TRANSFER_REASON_REGION_EXIT)}
	})
	deadlines := runDeadlines(r.s)
	r.placeAt(cityMap, 9, cityGate)
	cancel := recv(t, deadlines, "the handoff run")
	for range 400 {
		select {
		case <-entered:
			goto hung
		default:
			r.step()
		}
	}
	t.Fatal("position transaction never sent")
hung:
	cancel() // the run deadline
	if !r.healedWithin(cityMap, 400) {
		t.Fatal("player still handing off after the run deadline")
	}
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %s, want the source map", got)
	}
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("told %v, want WORLD_BUSY once", codes)
	}
	if calls := r.reloc.list(); len(calls) != 1 || !calls[0].Compensation || calls[0].To != cityMap {
		t.Fatalf("position transactions %+v, want the rollback", calls)
	}
}

// A region exit whose destination loop never answers the join (the player
// already left the source map and heard MapTransferNotice): at the run
// deadline the position is rolled back and the player rejoins the source
// map with a MAP_CHANGE snapshot (the client leaves its loading screen).
func TestHandoffRunEndsWhenJoinHangs(t *testing.T) {
	r := handoffHarness(t)
	deadlines := runDeadlines(r.s)
	r.placeAt(cityMap, 9, cityGate)
	cancel := recv(t, deadlines, "the handoff run")
	var frames []*pb.Envelope
	noticed := func() bool {
		frames = append(frames, r.dl.take("c-9")...)
		for _, env := range frames {
			if env.GetMapTransferNotice() != nil {
				return true
			}
		}
		return false
	}
	for range 400 {
		if noticed() {
			break
		}
		time.Sleep(time.Millisecond) // let the handoff run reach the notice under load; the 400 ticks bound game time
		r.stepMap(cityMap)           // the marsh loop never runs: the join hangs
	}
	if !noticed() {
		t.Fatal("never left the source map")
	}
	cancel() // the run deadline
	// Probe and step the source loop only: playerOn steps every loop, and a
	// marsh tick before the run sees its deadline would start the join,
	// which then finishes (onLoop lets a started task end) and the
	// character legitimately arrives. The marsh loop must stay stopped.
	for range 400 {
		if e, ok := playerOnly(r.harness, cityMap, 9); ok && !e.Handoff {
			break
		}
		time.Sleep(time.Millisecond) // let the rollback and rejoin run under load; the 400 ticks bound game time
		r.stepMap(cityMap)
	}
	if e, ok := playerOnly(r.harness, cityMap, 9); !ok || e.Handoff {
		t.Fatalf("not back on the source map (%v, handoff %v), on %q", ok, e.Handoff, r.mapOf(9))
	}
	expectSnapshotAfterNotice(t, append(frames, r.dl.take("c-9")...), cityMap)
	if calls := r.reloc.list(); len(calls) != 2 || !calls[1].Compensation {
		t.Fatalf("position transactions %+v, want the forward one and its rollback", calls)
	}
	if _, ok := r.playerOn(marshMap, 9); ok {
		t.Fatal("character also on the destination map")
	}
}

// The other end of a hung-looking join: the destination loop runs the join
// and only then the run's deadline arrives (fired in the same marsh tick,
// right after the join). onLoop lets a started task finish, so the
// character has arrived: on the destination map, nothing left on the
// source map, the forward position transaction stands and no rollback.
func TestHandoffRunJoinStartedBeforeDeadlineArrives(t *testing.T) {
	r := handoffHarness(t)
	deadlines := runDeadlines(r.s)
	r.placeAt(cityMap, 9, cityGate)
	cancel := recv(t, deadlines, "the handoff run")
	marsh := r.s.instances[marshMap]
	fired := false
	for range 400 {
		if !fired {
			if err := marsh.z.Exec(func(zone.Tick) {
				if _, ok := marsh.sc.Entities().ByCharacter(9); ok {
					cancel() // the run deadline, after the join ran
					fired = true
				}
			}); err != nil {
				t.Fatal(err)
			}
		}
		r.stepMap(cityMap)
		r.stepMap(marshMap)
		if fired && r.mapOf(9) == marshMap {
			break
		}
	}
	if !fired {
		t.Fatal("the join never ran on the destination loop")
	}
	r.steps(40) // whatever the run still does past its deadline
	if got := r.mapOf(9); got != marshMap {
		t.Fatalf("on %q, want the destination map", got)
	}
	if e, ok := r.playerOn(marshMap, 9); !ok || e.Handoff {
		t.Fatalf("on the destination map %v, handoff %v", ok, e.Handoff)
	}
	if _, ok := r.playerOn(cityMap, 9); ok {
		t.Fatal("entity left behind on the source map")
	}
	if calls := r.reloc.list(); len(calls) != 1 || calls[0].Compensation || calls[0].To != marshMap {
		t.Fatalf("position transactions %+v, want only the forward one to the destination", calls)
	}
}

// A recall whose position transaction hangs: at the run deadline the
// outcome counts as unknown (not moved, told WORLD_BUSY) and the run ends.
func TestRecallRunEndsWhenRelocatorHangs(t *testing.T) {
	entered := make(chan struct{}, 1)
	r := travelHarnessDeps(t, nil, func(d *Deps) {
		d.Relocator = &hangRelocator{inner: d.Relocator.(*fakeRelocator), entered: entered,
			hang: forwardOf(pb.MapTransferReason_MAP_TRANSFER_REASON_RECALL)}
	})
	r.toMarsh()
	from := geom.Pt{X: 45_000, Y: 50_000}
	r.placeAt(marshMap, 9, from)
	deadlines := runDeadlines(r.s)
	r.dl.take("c-9")
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	for range 1000 {
		select {
		case <-entered:
			goto hung
		default:
			r.step()
		}
	}
	t.Fatal("recall position transaction never sent")
hung:
	recv(t, deadlines, "the recall run")()
	if !r.healedWithin(marshMap, 400) {
		t.Fatal("player still waiting for its landing after the run deadline")
	}
	if e, _ := r.playerOn(marshMap, 9); e.Move.Pos() != from {
		t.Fatalf("moved to %v, want to stay at %v", e.Move.Pos(), from)
	}
	codes := errorCodes(r.dl.take("c-9"))
	if len(codes) == 0 || codes[len(codes)-1] != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("told %v, want WORLD_BUSY", codes)
	}
}

// The runtime binds asset_tx.handoff_run_timeout_ms above the wait for
// asset commands, one position transaction's worst case and the join.
func TestRuntimeBindsHandoffRunTimeout(t *testing.T) {
	r := handoffHarness(t)
	worst := num.Millis(r.rt.relocRetries+1)*r.rt.handoffWait + num.Millis(r.rt.relocRetries)*r.rt.relocBackoff
	if r.rt.handoffRun <= 2*r.rt.handoffWait+worst {
		t.Fatalf("handoff run timeout %d, want above %d", r.rt.handoffRun, 2*r.rt.handoffWait+worst)
	}
}

// A failed join puts the player back on the source map after it heard
// MapTransferNotice: it gets the source map's MAP_CHANGE snapshot.
func TestRejoinAfterNoticeSendsSourceSnapshot(t *testing.T) {
	r := handoffHarness(t)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) { strayOn(t, sc, marshArrival) })
	r.placeAt(cityMap, 9, cityGate)
	r.settle(20)
	if e, ok := r.playerOn(cityMap, 9); !ok || e.Handoff {
		t.Fatalf("on test_city %v handoff %v", ok, e.Handoff)
	}
	expectSnapshotAfterNotice(t, r.dl.take("c-9"), cityMap)
}

// A rejoin that fails too (after the rollback committed) leaves the player
// on no map: instead of a loading screen without end it is disconnected,
// and enters again at its database position.
func TestFailedRejoinDisconnects(t *testing.T) {
	r := handoffHarness(t)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) { strayOn(t, sc, marshArrival) })
	city := r.s.instances[cityMap]
	r.reloc.hook = func(rl port.Relocation) {
		if rl.Compensation { // the rejoin's join, queued after this, fails
			_ = city.z.Exec(func(zone.Tick) { strayOn(t, city.sc, cityArrival) })
		}
	}
	r.placeAt(cityMap, 9, cityGate)
	for i := 0; i < 400 && r.mapOf(9) != ""; i++ {
		r.settle(1)
	}
	if got := r.mapOf(9); got != "" {
		t.Fatalf("on %q, want no map", got)
	}
	if _, ok := r.dl.droppedCode("c-9"); !ok {
		t.Fatal("not disconnected: the client would stay on its loading screen")
	}
	expectRollback(t, r.reloc.list())
}

// strayOn adds a stray entity of character 9 to sc at at (a join of 9
// there then fails).
func strayOn(t *testing.T, sc *scene.Scene, at geom.Pt) {
	if _, err := sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Alive: true,
		Move: move.NewMover(at, 0, 0)}); err != nil {
		t.Error(err)
	}
}

// playerOnly reads character c's entity on map m like playerOn, stepping
// only m's loop while it waits (the other loops stay as they are).
func playerOnly(h *harness, m port.MapID, c port.CharacterID) (entity.Entity, bool) {
	h.t.Helper()
	in := h.s.instances[m]
	var e entity.Entity
	var ok bool
	done := make(chan struct{})
	if err := in.z.Exec(func(zone.Tick) {
		var p *entity.Entity
		if p, ok = in.sc.Entities().ByCharacter(c); ok {
			e = *p
		}
		close(done)
	}); err != nil {
		h.t.Fatal(err)
	}
	for {
		select {
		case <-done:
			return e, ok
		default:
			h.stepMap(m)
		}
	}
}
