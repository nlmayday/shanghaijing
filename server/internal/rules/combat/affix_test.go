package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// 10 §6 迅捷: the basic attack interval −10% (floored); the rank intervals
// of 10 §2 come out exact.
func TestScaledInterval(t *testing.T) {
	for _, c := range []struct {
		base num.Millis
		bps  int64
		want num.Millis
	}{{1600, -1000, 1440}, {1800, -1000, 1620}, {2000, -1000, 1800}, {1601, -1000, 1440}, {1600, 0, 1600}} {
		got, err := ScaledInterval(c.base, c.bps)
		if err != nil || got != c.want {
			t.Errorf("ScaledInterval(%d, %d) = %d %v, want %d", c.base, c.bps, got, err, c.want)
		}
	}
	if _, err := ScaledInterval(1600, -10000); err == nil {
		t.Error("a −100% interval was accepted")
	}
}

// 10 §6 共生: 10% per same-affix unit in range, at most 20%.
func TestAuraBonus(t *testing.T) {
	for n, want := range map[int]int64{0: 0, 1: 1000, 2: 2000, 3: 2000, 7: 2000} {
		if got := AuraBonus(n, 1000, 2000); got != want {
			t.Errorf("AuraBonus(%d) = %d, want %d", n, got, want)
		}
	}
}
