package loot

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// outcomeWait is the fixture for asset_tx.loop_outcome_timeout_ms.
const outcomeWait = 30_000

// ISS-394: a submitted plan whose outcome never comes back (the loop's
// task queue refused it) goes due again after the outcome wait and is
// resubmitted with the same death event ID; the first outcome closes it,
// a late one is ignored.
func TestLostOutcomeResubmittedAfterWait(t *testing.T) {
	b, _ := newBook(t)
	b.WithOutcomeWait(outcomeWait)
	b.Fights().Damaged(5, ownerChar, 0, 30, 1000, b.ReleaseOf("m_rare"))
	b.Died(corpse(5, "m_rare", 2000))
	plans, _ := b.Step(2000, env{})
	if len(plans) != 1 {
		t.Fatalf("%d plans", len(plans))
	}
	death := plans[0].DeathEvent
	if again, _ := b.Step(2000+outcomeWait-1, env{}); len(again) != 0 {
		t.Fatalf("resubmitted before the outcome wait: %d", len(again))
	}
	again, _ := b.Step(2000+outcomeWait, env{})
	if len(again) != 1 || again[0].DeathEvent != death || again[0].PlanHash != plans[0].PlanHash {
		t.Fatalf("lost outcome not resubmitted: %+v", again)
	}
	if more, _ := b.Step(2000+outcomeWait+1, env{}); len(more) != 0 {
		t.Fatalf("resubmitted twice in a row: %d", len(more))
	}
	if _, done := b.Settled(death, lootplan.SettleResult{DeathEvent: death}, nil); !done {
		t.Fatal("first outcome not taken")
	}
	if _, done := b.Settled(death, lootplan.SettleResult{DeathEvent: death}, nil); done {
		t.Fatal("late duplicate outcome settled the plan again")
	}
	if late, _ := b.Step(2000+10*outcomeWait, env{}); len(late) != 0 || b.Open() != 0 {
		t.Fatalf("settled plan resubmitted: %d, open %d", len(late), b.Open())
	}
}

// An unknown outcome resubmits at once and restarts the plan's wait.
func TestUnknownOutcomeRestartsWait(t *testing.T) {
	b, _ := newBook(t)
	b.WithOutcomeWait(outcomeWait)
	b.Fights().Damaged(5, ownerChar, 0, 30, 1000, b.ReleaseOf("m_rare"))
	b.Died(corpse(5, "m_rare", 2000))
	plans, _ := b.Step(2000, env{})
	death := plans[0].DeathEvent
	b.Settled(death, lootplan.SettleResult{}, context.DeadlineExceeded)
	if again, _ := b.Step(9000, env{}); len(again) != 1 {
		t.Fatalf("unknown outcome not resubmitted: %d", len(again))
	}
	if early, _ := b.Step(2000+outcomeWait, env{}); len(early) != 0 {
		t.Fatalf("the first send's wait still counted: %d", len(early))
	}
	if late, _ := b.Step(9000+outcomeWait, env{}); len(late) != 1 {
		t.Fatalf("the resend's wait did not count: %d", len(late))
	}
}

// Without an outcome wait (0) a plan waits for its outcome forever, as
// before ISS-394 (books built in tests without the parameter).
func TestNoOutcomeWaitNeverResubmits(t *testing.T) {
	b, _ := newBook(t)
	b.Fights().Damaged(5, ownerChar, 0, 30, 1000, b.ReleaseOf("m_rare"))
	b.Died(corpse(5, "m_rare", 2000))
	b.Step(2000, env{})
	if again, _ := b.Step(2000+100*outcomeWait, env{}); len(again) != 0 {
		t.Fatalf("resubmitted without an outcome wait: %d", len(again))
	}
}

// BenchmarkBookStepInFlight is the death phase's book step with 64 plans
// waiting for their outcomes, none due: no allocation (hot path).
func BenchmarkBookStepInFlight(b *testing.B) {
	bk, _ := newBook(b)
	bk.WithOutcomeWait(outcomeWait)
	for i := range 64 {
		e := uint64(100 + i)
		bk.Fights().Damaged(e, ownerChar, 0, 30, 1000, bk.ReleaseOf("m_rare"))
		bk.Died(corpse(e, "m_rare", 2000))
	}
	if plans, _ := bk.Step(2000, env{}); len(plans) != 64 {
		b.Fatalf("%d plans", len(plans))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if plans, _ := bk.Step(3000, env{}); len(plans) != 0 {
			b.Fatal("plan due")
		}
	}
}
