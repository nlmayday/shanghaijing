package attr_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ISS-360 (总指挥 2026-12-27): realm nodes 1 to LowRealmMaxNode add
// LowRealmBonus to the field out-of-combat HP rate; from the next node the
// bonus is 0. In a camp safe zone the rate is the larger of the safe zone
// rate and the field rate with the bonus (no design source: the larger).
func TestHPRegenRatesPerSecond(t *testing.T) {
	r := attr.HPRegenRates{Field: 200, SafeZone: 500, LowRealmBonus: 300, LowRealmMaxNode: 4}
	cases := []struct {
		name   string
		node   build.Node
		inSafe bool
		want   num.BPS
	}{
		{"node 1 field", 1, false, 500},
		{"node 4 field", 4, false, 500},
		{"node 5 field: no bonus", 5, false, 200},
		{"node 20 field", 20, false, 200},
		{"node 0 (not a realm node): no bonus", 0, false, 200},
		{"node 1 safe zone: max(500, 500)", 1, true, 500},
		{"node 5 safe zone", 5, true, 500},
	}
	for _, c := range cases {
		if got := r.PerSecond(c.node, c.inSafe); got != c.want {
			t.Errorf("%s: PerSecond = %d, want %d", c.name, got, c.want)
		}
	}
	big := attr.HPRegenRates{Field: 200, SafeZone: 500, LowRealmBonus: 450, LowRealmMaxNode: 4}
	if got := big.PerSecond(2, true); got != 650 {
		t.Errorf("safe zone below the boosted field rate: PerSecond = %d, want 650 (the larger)", got)
	}
	if got := (attr.HPRegenRates{Field: 200, SafeZone: 500}).PerSecond(1, false); got != 200 {
		t.Errorf("no bonus configured: PerSecond = %d, want 200", got)
	}
}
