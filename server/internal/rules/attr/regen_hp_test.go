package attr_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DEC-2026-169: out of combat, HP regenerates a share of HP_MAX per second
// in basis points (field 200 = 2%, camp safe zone 500 = 5%; placeholders).
// The fraction below one HP carries over in integers, so slicing time does
// not change the total; a full pool returns the maximum and drops the carry.
func TestRegenHP(t *testing.T) {
	cases := []struct {
		name              string
		hp, max, bps      int64
		elapsed           num.Millis
		carry             int64
		wantHP, wantCarry int64
	}{
		{"one second field 2%", 500, 1000, 200, 1000, 0, 520, 0},
		{"one second safe zone 5%", 500, 1000, 500, 1000, 0, 550, 0},
		{"fraction carried", 0, 1234, 200, 1000, 0, 24, 6_800_000},
		{"carry completes an HP", 24, 1234, 200, 1000, 6_800_000, 49, 3_600_000},
		{"capped at max", 990, 1000, 500, 1000, 0, 1000, 0},
		{"over max", 1200, 1000, 200, 1000, 77, 1000, 0},
		{"zero rate keeps carry", 10, 1000, 0, 1000, 5, 10, 5},
		{"zero elapsed keeps carry", 10, 1000, 200, 0, 5, 10, 5},
	}
	for _, c := range cases {
		hp, carry := attr.RegenHP(c.hp, c.max, c.bps, c.elapsed, c.carry)
		if hp != c.wantHP || carry != c.wantCarry {
			t.Errorf("%s: RegenHP = %d carry %d, want %d carry %d", c.name, hp, carry, c.wantHP, c.wantCarry)
		}
	}
	hp, carry := int64(0), int64(0)
	for i := 0; i < 10; i++ { // ten one-second pulses
		hp, carry = attr.RegenHP(hp, 1234, 200, 1000, carry)
	}
	if one, _ := attr.RegenHP(0, 1234, 200, num.Millis(10_000), 0); one != hp || hp != 246 {
		t.Fatalf("ten pulses %d, one 10 s step %d, want floor(246.8) = 246", hp, one)
	}
}
