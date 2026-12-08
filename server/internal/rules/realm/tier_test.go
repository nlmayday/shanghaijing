package realm

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// An item's realm_tier is the realm_order of a major realm (24 §3.1): its
// economy multiplier is that realm's radicand (r = √radicand).
func TestTierMultiplier(t *testing.T) {
	p := loadParams(t)
	for tier, want := range map[int]num.RealmRadicand{1: 1, 2: 2, 3: 4, 4: 8, 5: 16} {
		got, err := TierMultiplier(p, tier)
		if err != nil || got != want {
			t.Errorf("tier %d: %d %v, want %d", tier, got, err, want)
		}
	}
	if _, err := TierMultiplier(p, 9); !errors.Is(err, ErrUnknown) {
		t.Errorf("tier 9: %v, want ErrUnknown", err)
	}
}
