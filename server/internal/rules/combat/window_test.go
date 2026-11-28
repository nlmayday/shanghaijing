package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DEC-2026-103: windows are half-open like status expiry: the opening
// instant is inside, the closing instant (start + length) is not.
func TestWindowHalfOpen(t *testing.T) {
	for _, tc := range []struct {
		at   num.Millis
		want bool
	}{{999, false}, {1000, true}, {1599, true}, {1600, false}, {1601, false}} {
		if got := InWindow(1000, 600, tc.at); got != tc.want {
			t.Errorf("InWindow(1000, 600, %d) = %v, want %v", tc.at, got, tc.want)
		}
		if got := Expired(1600, tc.at); got != (tc.at >= 1600) {
			t.Errorf("Expired(1600, %d) = %v, want %v", tc.at, got, tc.at >= 1600)
		}
	}
}
