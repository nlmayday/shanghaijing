package world

import (
	"context"
	"errors"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Time and random control of a private range (TR-20, TR-21, P1-A20).

func (f *rangeFight) setTime(by port.GMCaller, id string, req *pb.SetRangeTimeRequest) (*pb.SetRangeTimeResponse, error) {
	req.MapInstanceId = id
	return await(f.h, func() (*pb.SetRangeTimeResponse, error) { return f.h.s.SetRangeTime(context.Background(), by, req) })
}

func (f *rangeFight) setRandom(by port.GMCaller, id string, req *pb.SetRangeRandomRequest) (*pb.SetRangeRandomResponse, error) {
	req.MapInstanceId = id
	return await(f.h, func() (*pb.SetRangeRandomResponse, error) { return f.h.s.SetRangeRandom(context.Background(), by, req) })
}

// tickOf is the range loop's latest tick sequence.
func (f *rangeFight) tickOf(t *testing.T) uint64 {
	t.Helper()
	var seq uint64
	f.h.onInstance(f.id, func(tk zone.Tick, _ *scene.Scene) { seq = tk.Seq })
	return seq
}

func (f *rangeFight) dummyHP(t *testing.T) int64 {
	t.Helper()
	var hp int64
	f.h.onInstance(f.id, func(_ zone.Tick, sc *scene.Scene) {
		d, _ := sc.Entities().Get(entity.ID(f.dummy))
		hp = d.Combat.HP
	})
	return hp
}

// A range pauses (nothing moves, a cast waits, GM commands still work),
// steps by whole ticks and runs at another speed; an open map refuses
// every time control with GM_RANGE_ONLY, another session's range with
// PERMISSION_DENIED.
func TestRangeTimeControl(t *testing.T) {
	f := newRangeFight(t)
	if res, err := f.setTime(gmA, f.id, &pb.SetRangeTimeRequest{Paused: true}); err != nil || !res.GetPaused() || res.GetSpeedBps() != 10_000 {
		t.Fatalf("pause %v %v", res, err)
	}
	before, hp := f.tickOf(t), f.dummyHP(t)
	f.cast(t, "qmj_a0", 20)
	if f.tickOf(t) != before || f.dummyHP(t) != hp {
		t.Fatalf("paused range ran: tick %d→%d, dummy HP %d→%d", before, f.tickOf(t), hp, f.dummyHP(t))
	}
	if _, err := f.setTime(gmA, f.id, &pb.SetRangeTimeRequest{Paused: true, StepTicks: 4}); err != nil {
		t.Fatal(err)
	}
	f.h.steps(3)
	if got := f.tickOf(t); got != before+4 {
		t.Fatalf("step of 4 ticks: %d→%d", before, got)
	}
	if _, err := f.setTime(gmA, f.id, &pb.SetRangeTimeRequest{Paused: false, SpeedBps: 20_000}); err != nil {
		t.Fatal(err)
	}
	at := f.tickOf(t)
	f.h.steps(10)
	// tickOf's own interval runs two more ticks at 2x: 20 ticks of the ten
	// intervals plus those two.
	if got := f.tickOf(t) - at; got != 22 {
		t.Fatalf("2x over 10 intervals: %d ticks", got)
	}
	if f.dummyHP(t) >= hp {
		t.Fatal("the waiting cast never landed after resuming")
	}
	if _, err := f.setTime(gmA, f.id, &pb.SetRangeTimeRequest{SpeedBps: 1}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE {
		t.Fatalf("speed out of range: %v", err)
	}
	if _, err := f.setTime(gmA, "w01#1", &pb.SetRangeTimeRequest{Paused: true}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY {
		t.Fatalf("open map: %v", err)
	}
	if _, err := f.setTime(gmB, f.id, &pb.SetRangeTimeRequest{Paused: true}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("other session: %v", err)
	}
}

// Forced crit, forced no-crit and a fixed seed work in a range only and
// mark every settlement as forced; an open map refuses them, and its scene
// refuses a control even from inside.
func TestRangeRandomControl(t *testing.T) {
	f := newRangeFight(t)
	res, err := f.setRandom(gmA, f.id, &pb.SetRangeRandomRequest{CritControl: pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_CRIT})
	if err != nil || res.GetCritControl() != pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_CRIT {
		t.Fatalf("force crit %v %v", res, err)
	}
	f.cast(t, "qmj_a0", 20)
	f.cast(t, "qmj_a3", 20)
	got, err := f.details(t, gmA, 0)
	if err != nil || len(got.GetDetails()) < 2 {
		t.Fatalf("details %v %v", got, err)
	}
	last := checkForced(t, got.GetDetails(), true, pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_CRIT, 0)
	if _, err := f.setRandom(gmA, f.id, &pb.SetRangeRandomRequest{FixedSeed: 4242, CritControl: pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_NO_CRIT}); err != nil {
		t.Fatal(err)
	}
	f.cast(t, "qmj_a0", 20)
	got, _ = f.details(t, gmA, last)
	last = checkForced(t, got.GetDetails(), false, pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_NO_CRIT, 4242)
	if _, err := f.setRandom(gmA, f.id, &pb.SetRangeRandomRequest{CritControl: pb.RangeCritControl_RANGE_CRIT_CONTROL_NONE}); err != nil {
		t.Fatal(err)
	}
	f.cast(t, "qmj_a0", 20)
	got, _ = f.details(t, gmA, last)
	for _, d := range got.GetDetails() {
		if d.GetForced() || d.GetFixedSeed() {
			t.Errorf("control cleared, settlement %d still forced", d.GetSettlementId())
		}
	}
	if _, err := f.setRandom(gmA, "w01#1", &pb.SetRangeRandomRequest{CritControl: pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_CRIT}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY {
		t.Fatalf("open map: %v", err)
	}
	if _, err := f.setRandom(gmB, f.id, &pb.SetRangeRandomRequest{FixedSeed: 1}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("other session: %v", err)
	}
	f.h.onLoop(char, func(zone.Tick) {
		if err := f.h.s.instances[f.h.rt.spawnMap].sc.SetRandomControl(resolve.Control{Crit: resolve.CritAlways}); !errors.Is(err, scene.ErrRangeOnly) {
			t.Errorf("open map scene control: %v", err)
		}
	})
}

// checkForced asserts every detail carries the control and returns the last
// settlement ID.
func checkForced(t *testing.T, ds []*pb.SettlementDetail, crit bool, ctl pb.RangeCritControl, seed uint64) uint64 {
	t.Helper()
	var last uint64
	for _, d := range ds {
		last = d.GetSettlementId()
		if d.GetKind() == pb.SettlementKind_SETTLEMENT_KIND_SHIELD {
			continue
		}
		if !d.GetForced() || d.GetCritical() != crit || d.GetCritControl() != ctl {
			t.Errorf("settlement %d: forced %v crit %v control %v", last, d.GetForced(), d.GetCritical(), d.GetCritControl())
		}
		if seed != 0 && (!d.GetFixedSeed() || d.GetRngEventId() != seed || d.GetRngEventId() == d.GetRootEventId()) {
			t.Errorf("settlement %d: fixed seed %v rng event %d root %d", last, d.GetFixedSeed(), d.GetRngEventId(), d.GetRootEventId())
		}
	}
	if len(ds) == 0 {
		t.Fatal("no settlements")
	}
	return last
}
