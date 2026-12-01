package move_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// anti_cheat_rules as entered (05_technology/01 §8.1): × 1.10, 1000 ms
// window, 0.5 m slack.
var budgetRules = move.BudgetRules{Tolerance: 11000, Window: 1000, Slack: 500}

// The cap counts the slack once: 5000 mm/s × 1.10 × 1 s + 500 = 6000 mm;
// at the 8 m/s ground cap 8.8 m + 0.5 m = 9.3 m (§8.1).
func TestBudgetCap(t *testing.T) {
	for _, c := range []struct{ speed, want int64 }{{5000, 6000}, {8000, 9300}, {0, 500}, {5123, 6135}} {
		if got := budgetRules.Cap(c.speed); got != c.want {
			t.Errorf("cap at %d mm/s = %d, want %d", c.speed, got, c.want)
		}
	}
}

// Refill is speed × 1.10 per server millisecond, floored to whole
// millimetres (DEC-2026-107①) with the remainder carried, so flooring loses
// nothing over time; never above the cap.
func TestBudgetRefillFloorsToMillimetres(t *testing.T) {
	var b move.Budget
	b.Reset(budgetRules, 0, 5123)
	if !b.TrySpend(b.Balance()) || b.Balance() != 0 {
		t.Fatalf("drain: balance %d", b.Balance())
	}
	b.Refill(budgetRules, 1, 5123) // 5123 × 1.1 × 1 ms = 5.6353 mm → 5
	if b.Balance() != 5 {
		t.Fatalf("after 1 ms: %d, want 5 (floor of 5.6353)", b.Balance())
	}
	for ms := num.Millis(2); ms <= 1000; ms++ {
		b.Refill(budgetRules, ms, 5123)
	}
	// 1000 ms × 5.6353 = 5635.3 → 5635 exactly: the remainder carried.
	if b.Balance() != 5635 {
		t.Fatalf("after 1000 × 1 ms: %d, want 5635", b.Balance())
	}
	b.Refill(budgetRules, 10_000, 5123)
	if b.Balance() != budgetRules.Cap(5123) {
		t.Fatalf("after 10 s: %d, want the cap %d", b.Balance(), budgetRules.Cap(5123))
	}
}

// SEC-007: a client that claims one slack per segment gets the slack only
// once, from the cap; over a long run the accepted distance is at most the
// refill rate × time plus one cap.
func TestBudgetSlackCountedOnceSEC007(t *testing.T) {
	var b move.Budget
	b.Reset(budgetRules, 0, 5000)
	const tick = 50
	seg := int64(5000*11*tick/10/1000) + budgetRules.Slack // 275 + 500 mm per tick
	var accepted int64
	for ms := num.Millis(tick); ms <= 600_000; ms += tick {
		b.Refill(budgetRules, ms, 5000)
		if b.TrySpend(seg) {
			accepted += seg
		}
	}
	limit := int64(5500*600) + budgetRules.Cap(5000) // 10 min at 5.5 m/s + one cap
	if accepted > limit {
		t.Fatalf("accepted %d mm in 10 min, limit %d (slack counted per segment)", accepted, limit)
	}
	if accepted < int64(5500*600)-int64(seg) {
		t.Fatalf("accepted %d mm, an honest refill gives about %d", accepted, 5500*600)
	}
}
