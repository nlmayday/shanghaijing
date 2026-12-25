package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// 04§7.2 BCD-H1 “多丹修同阵取最高效果”: same-skill heal areas are ranked by
// the caster-side heal locked when spawned, before any target term:
// floor((average attack × coefficient + base) × (1 + heal bonus)).
func TestAreaHealPotency(t *testing.T) {
	cases := []struct {
		name           string
		atkMin, atkMax int64
		bonus          int64
		coef           int64
		base, want     int64
	}{
		{"35% of 100", 100, 100, 0, 3500, 0, 35},
		{"heal bonus 20%", 100, 100, 2000, 3500, 0, 42},
		{"base and bonus", 100, 100, 2000, 3500, 10, 54},
		{"odd average floors once at the end", 100, 101, 0, 10000, 0, 100}, // 100.5 → 100
		{"odd average with bonus", 100, 101, 2000, 10000, 0, 120},          // 100.5 × 1.2 = 120.6 → 120
	}
	for _, c := range cases {
		s := snap(1, map[attr.StatID]int64{attr.StatAtkMin: c.atkMin, attr.StatAtkMax: c.atkMax, attr.StatHealBonus: c.bonus})
		got, err := AreaHealPotency(s, num.RatioFP(c.coef), c.base)
		if err != nil || got != c.want {
			t.Errorf("%s: %d, %v; want %d", c.name, got, err, c.want)
		}
	}
	if _, err := AreaHealPotency(snap(1, nil), -1, 0); err == nil {
		t.Error("negative coefficient accepted")
	}
}
