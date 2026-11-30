package attr_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// MP_REGEN is a share of MP_MAX per second in basis points (02_requirements/05
// §2.1): 150 bps of 90 MP is 1.35 MP/s. Fractions carry over exactly, so
// ticking in 50 ms steps gives the same total as one long step, and a full
// pool stops regenerating without banking a carry.
func TestRegenMP(t *testing.T) {
	mp, carry := int64(0), int64(0)
	for i := 0; i < 200; i++ { // 10 s in 50 ms ticks
		mp, carry = attr.RegenMP(mp, 90, 150, 50, carry)
	}
	if mp != 13 {
		t.Fatalf("after 10 s: %d MP, want floor(13.5) = 13", mp)
	}
	if one, _ := attr.RegenMP(0, 90, 150, num.Millis(10_000), 0); one != mp {
		t.Fatalf("one 10 s step %d, ticked %d", one, mp)
	}
	if got, c := attr.RegenMP(89, 90, 150, 1000, 0); got != 90 || c != 0 {
		t.Fatalf("capped at max: %d carry %d", got, c)
	}
	if got, c := attr.RegenMP(95, 90, 150, 50, 7); got != 90 || c != 0 {
		t.Fatalf("over max: %d carry %d", got, c)
	}
	if got, _ := attr.RegenMP(10, 90, 0, 1000, 0); got != 10 {
		t.Fatalf("no regen stat: %d", got)
	}
}
