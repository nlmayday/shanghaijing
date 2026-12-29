package combat

import (
	"errors"
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Settling a damage over time early (04 §7.2 百毒归炉; combat-and-items.md
// 合同变更 2026-12-30): the ticks not landed yet, at the instance's
// per-tick coefficient and flat damage, times the ratio, floor, become one
// instance whose single tick is the hit; layers stay with the instance
// (DotTick multiplies them, as for a tick).
func TestSettleRemainingCombinesRemainingTicks(t *testing.T) {
	d := NewDot("7", "poison_dot", snap(9, avgAttack(100, nil)), 1000, 3, 0, 6000, 1000)
	d.Stacks = 3
	cases := []struct {
		name   string
		landed int64
		ratio  num.RatioFP
		coef   num.RatioFP
		flat   int64
		left   int64
	}{
		{"none landed, half", 0, 5000, 3000, 9, 6},
		{"two landed, half", 2, 5000, 2000, 6, 4},
		{"five landed, half floors the flat", 5, 5000, 500, 1, 1},
		{"whole ratio", 4, num.RatioOne, 2000, 6, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, left, err := SettleRemaining(d, tc.landed, tc.ratio)
			if err != nil {
				t.Fatal(err)
			}
			if left != tc.left || got.Coefficient != tc.coef || got.Flat != tc.flat || got.Stacks != 3 {
				t.Fatalf("got coef %d flat %d stacks %d left %d, want %d %d 3 %d", got.Coefficient, got.Flat, got.Stacks, left,
					tc.coef, tc.flat, tc.left)
			}
			if !reflect.DeepEqual(got.Attacker, d.Attacker) || got.Source != d.Source || got.CanCrit != d.CanCrit {
				t.Fatalf("snapshot or flags not kept: %+v", got)
			}
			in := got.HitInput(DotTickInput{})
			if in.Coefficient != tc.coef*3 || in.FlatDamage != tc.flat*3 {
				t.Fatalf("the one hit settles coef %d flat %d, want layers × %d, %d", in.Coefficient, in.FlatDamage, tc.coef, tc.flat)
			}
		})
	}
}

// Nothing left, a ratio outside (0, 1] or more ticks landed than the
// instance has are refused.
func TestSettleRemainingRefuses(t *testing.T) {
	d := NewDot("7", "poison_dot", snap(9, avgAttack(100, nil)), 1000, 0, 0, 3000, 1000)
	for _, tc := range []struct {
		landed int64
		ratio  num.RatioFP
	}{{3, 5000}, {4, 5000}, {0, 0}, {0, -1}, {0, num.RatioOne + 1}, {-1, 5000}} {
		if _, _, err := SettleRemaining(d, tc.landed, tc.ratio); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("landed %d ratio %d: err %v, want ErrInvalidInput", tc.landed, tc.ratio, err)
		}
	}
}
