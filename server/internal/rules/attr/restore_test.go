package attr

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// 50% of 1000 is 500, of 1001 is 500 (floor); a positive maximum never
// restores to zero; 100% restores all.
func TestRestoreShare(t *testing.T) {
	for _, c := range []struct {
		max  int64
		bps  num.BPS
		want int64
	}{{1000, 5000, 500}, {1001, 5000, 500}, {1, 5000, 1}, {0, 5000, 0}, {90, 10000, 90}} {
		if got := RestoreShare(c.max, c.bps); got != c.want {
			t.Errorf("RestoreShare(%d, %d) = %d, want %d", c.max, c.bps, got, c.want)
		}
	}
}
