package timeline

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
)

// A one-way kill time (04 §3.1 "A→B") is measured with A undying: A keeps
// fighting and never leaves (its HP refills when it would fall), so the
// run ends when B falls; the fight is otherwise unchanged (B still attacks,
// A still takes the hits).
func TestUndyingCombatantNeverFalls(t *testing.T) {
	p, f := loadKernel(t)
	a := anchorFighter(f, "a", 0)
	a.Panel.Stats[attr.StatHPMax] = attr.StatValue{Stat: attr.StatHPMax, Effective: 50}
	a.Undying = true
	r := run(t, p, pvp(3, 120_000), a, anchorFighter(f, "b", 1))
	if r.EndReason != EndKill || r.WinnerSide != 0 {
		t.Fatalf("undying A: end %s winner %d, want B killed", r.EndReason, r.WinnerSide)
	}
	took, hits := int64(0), 0
	for _, e := range r.Events {
		if e.Kind == EventDeath && e.Source == "a" {
			t.Fatalf("undying A died at %d ms", e.At)
		}
		if e.Kind == EventHit && e.Target == "a" {
			took += e.Damage.HPDamage
			if e.Damage.HPDamage > 0 {
				hits++
			}
		}
	}
	// HP 50 falls to zero on B's first hit; the undying A is refilled, so
	// later hits still deal HP damage (take-hit mechanics keep working)
	if took == 0 || hits < 2 {
		t.Fatalf("B dealt %d HP damage in %d damaging hits to the undying A", took, hits)
	}
	b := anchorFighter(f, "b", 1)
	b.Undying = true
	if r := run(t, p, pvp(3, 10_000), a, b); r.EndReason != EndTimeout || r.WinnerSide != -1 {
		t.Fatalf("both undying: %s winner %d", r.EndReason, r.WinnerSide)
	}
}
