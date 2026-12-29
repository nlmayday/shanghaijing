package world

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// fakeKills answers SettleKill calls in order and records the plans.
// The world calls it on the plan's own goroutine (service.go: go
// s.settleKill), so a test that steps the loops must wait for the call
// (awaitPlans) before reading plans.
type fakeKills struct {
	mu     sync.Mutex
	plans  []lootplan.Plan
	answer func(n int) (lootplan.SettleResult, error)
	sent   chan struct{} // optional: signalled after each recorded plan
}

func (f *fakeKills) SettleKill(_ context.Context, p lootplan.Plan) (lootplan.SettleResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.plans = append(f.plans, p)
	if f.sent != nil {
		select { // coalesced: awaitPlans rereads the count
		case f.sent <- struct{}{}:
		default:
		}
	}
	return f.answer(len(f.plans))
}

func (f *fakeKills) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.plans)
}

// awaitPlans blocks until at least n plans were sent, woken by each
// SettleKill call (f.sent must be set). The wall-clock bound only turns a
// plan that never comes into a failure instead of a hang.
func (f *fakeKills) awaitPlans(t testing.TB, n int) {
	t.Helper()
	fail := time.NewTimer(10 * time.Second)
	defer fail.Stop()
	for f.count() < n {
		select {
		case <-f.sent:
		case <-fail.C:
			t.Fatalf("%d kill settlement plans sent, want %d", f.count(), n)
		}
	}
}

func killRig(t *testing.T, f *fakeKills) (*handoffRig, *pauses) {
	t.Helper()
	r := handoffHarness(t)
	r.s.deps.Kills = f
	p := &pauses{}
	r.s.pause = p.wait
	return r, p
}

var testPlan = lootplan.Plan{DeathEvent: 77, PlanHash: "h"}

// An unknown outcome resends the same plan (same death event ID) after the
// unknown-query backoff; a result ends the resends (CONTRACT.md §7).
func TestSettleKillResendsUnknown(t *testing.T) {
	f := &fakeKills{answer: func(n int) (lootplan.SettleResult, error) {
		if n <= 2 {
			return lootplan.SettleResult{}, context.DeadlineExceeded
		}
		return lootplan.SettleResult{DeathEvent: 77}, nil
	}}
	r, p := killRig(t, f)
	res, err := r.s.settleResend(context.Background(), testPlan)
	if err != nil || res.DeathEvent != 77 {
		t.Fatalf("result %+v, %v", res, err)
	}
	if len(f.plans) != 3 || f.plans[2].PlanHash != "h" || f.plans[2].DeathEvent != 77 {
		t.Fatalf("plans sent %+v", f.plans)
	}
	if got := p.got(); len(got) != 2 || got[0] != r.rt.relocBackoff {
		t.Fatalf("pauses %v", got)
	}
}

// A refusal is final: no resend.
func TestSettleKillRefusalIsFinal(t *testing.T) {
	f := &fakeKills{answer: func(int) (lootplan.SettleResult, error) {
		return lootplan.SettleResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "refused")
	}}
	r, _ := killRig(t, f)
	_, err := r.s.settleResend(context.Background(), testPlan)
	var pe *port.Error
	if !errors.As(err, &pe) || len(f.plans) != 1 {
		t.Fatalf("err %v after %d sends", err, len(f.plans))
	}
}

// Still unknown after the resends: the error goes back unknown (the loop
// keeps the plan and submits it again later).
func TestSettleKillGivesUpUnknown(t *testing.T) {
	f := &fakeKills{answer: func(int) (lootplan.SettleResult, error) {
		return lootplan.SettleResult{}, context.DeadlineExceeded
	}}
	r, _ := killRig(t, f)
	_, err := r.s.settleResend(context.Background(), testPlan)
	var pe *port.Error
	if err == nil || errors.As(err, &pe) || len(f.plans) != 1+r.rt.relocRetries {
		t.Fatalf("err %v after %d sends, want %d", err, len(f.plans), 1+r.rt.relocRetries)
	}
}

// Without a wired B line the kill settles against the S05 stub and is
// refused with UNAVAILABLE.
func TestSettleKillDefaultsToUnavailable(t *testing.T) {
	r, _ := killRig(t, nil)
	r.s.deps.Kills = nil
	_, err := r.s.settleResend(context.Background(), testPlan)
	if port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("err %v", err)
	}
}

// Open maps get a kill settlement book when the service has an ID source;
// the book plans with the map's region.
func TestOpenMapsGetALootBook(t *testing.T) {
	src, maps := handoffFixture(t)
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	if rt.loot == nil {
		t.Fatal("no loot rules assembled")
	}
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	s, err := NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: rt,
		LootIDs: id.NewSequence(1)})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range s.instances {
		if !in.sc.HasLoot() {
			t.Fatalf("map %s has no loot book", in.mapID)
		}
	}
}
