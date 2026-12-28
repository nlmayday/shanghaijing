package cast_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// P2-F04: a skill repeating its strike (a repeat_strikes_on_status row,
// 万灵同契) casts with its row's per-strike coefficient: the strikes are
// the content module's, each one settles the row once. The timeline still
// folds them into one hit (bind.TimelineKit.Contract), so the per-hit
// coefficient is the book's, not the kit's.
func TestRepeatStrikesPerHitCoefficient(t *testing.T) {
	bk := book(t)
	en, ok := bk.Entry("wly_q2")
	if !ok {
		t.Fatal("no entry wly_q2")
	}
	var strikes bool
	for _, id := range en.Effects {
		if d, ok := bk.Effect(id); ok && d.Handler == cast.HandlerRepeatStrikes {
			strikes = true
		}
	}
	if !strikes {
		t.Fatal("wly_q2 applies no repeat-strike row")
	}
	if en.Contract.Coefficient != en.HitCoefficient {
		t.Fatalf("cast coefficient %d, row per-strike coefficient %d", en.Contract.Coefficient, en.HitCoefficient)
	}
}
