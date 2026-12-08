package combat

import (
	"errors"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ISS-266 (总指挥 2026-12-08): the whole bottle is computed exactly,
// total = max × ratio per tick × ticks × min(1, r_item ÷ r_holder) × (1 + bonus);
// tick k = floor(total×k/n) − floor(total×(k−1)/n); each tick is clipped to
// the missing amount at that moment.

func ticksOf(t *testing.T, d PotionDose) []int64 {
	t.Helper()
	total, err := PotionTotal(d)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int64, d.Ticks)
	for k := 1; k <= d.Ticks; k++ {
		if out[k-1], err = PotionTickAt(total, k, d.Ticks); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// 化神 holder, max HP 1000, tier-one 归血散 (3% × 5, scale 1/4): total 37.5,
// ticks 7/8/7/8/7, sum 37.
func TestPotionLowTierOnTopRealm(t *testing.T) {
	d := PotionDose{Max: 1000, Ratio: 300, Ticks: 5, ItemRealm: num.RealmQiRefining, HolderRealm: num.RealmSpiritTransformation}
	if got, want := ticksOf(t, d), []int64{7, 8, 7, 8, 7}; !slices.Equal(got, want) {
		t.Errorf("ticks %v, want %v", got, want)
	}
	total, _ := PotionTotal(d)
	if f, err := total.Floor(); err != nil || f != 37 {
		t.Errorf("floor(total) = %d, %v; want 37", f, err)
	}
}

// Tier-two 回灵散 on a 化神 holder (scale √2/4) with the potion bonus at its
// combat cap of 30% (05 §10.2, capped by the caller): max MP 1000, 4% × 5,
// total = 260 × √2/4 = 91.92…, ticks 18/18/19/18/18.
func TestPotionLowTierWithCappedBonus(t *testing.T) {
	d := PotionDose{Max: 1000, Ratio: 400, Ticks: 5, ItemRealm: num.RealmFoundation, HolderRealm: num.RealmSpiritTransformation, Bonus: 3000}
	if got, want := ticksOf(t, d), []int64{18, 18, 19, 18, 18}; !slices.Equal(got, want) {
		t.Errorf("ticks %v, want %v", got, want)
	}
}

// A potion of a higher tier than the holder is not scaled up: min(1, …).
func TestPotionHigherTierIsNotScaledUp(t *testing.T) {
	d := PotionDose{Max: 1000, Ratio: 400, Ticks: 5, ItemRealm: num.RealmSpiritTransformation, HolderRealm: num.RealmQiRefining}
	if got, want := ticksOf(t, d), []int64{40, 40, 40, 40, 40}; !slices.Equal(got, want) {
		t.Errorf("ticks %v, want %v", got, want)
	}
}

// The n ticks sum to floor(total) exactly.
func TestPotionTicksSumToFloorOfTotal(t *testing.T) {
	realms := []num.RealmRadicand{num.RealmQiRefining, num.RealmFoundation, num.RealmCoreFormation, num.RealmNascentSoul, num.RealmSpiritTransformation}
	for _, item := range realms {
		for _, holder := range realms {
			for _, mx := range []int64{1, 7, 999, 12345} {
				for _, ticks := range []int{1, 3, 5, 7} {
					d := PotionDose{Max: mx, Ratio: 333, Ticks: ticks, ItemRealm: item, HolderRealm: holder, Bonus: 1700}
					var sum int64
					for _, v := range ticksOf(t, d) {
						sum += v
					}
					total, _ := PotionTotal(d)
					if f, _ := total.Floor(); sum != f {
						t.Errorf("%+v: ticks sum %d, floor(total) %d", d, sum, f)
					}
				}
			}
		}
	}
}

// Each tick is clipped to the missing amount; what is clipped is lost.
func TestPotionGrantClipsToMissing(t *testing.T) {
	cases := []struct{ tick, cur, max, want int64 }{
		{40, 990, 1000, 10},
		{40, 1000, 1000, 0},
		{40, 0, 1000, 40},
	}
	for _, c := range cases {
		got, err := PotionGrant(c.tick, c.cur, c.max)
		if err != nil || got != c.want {
			t.Errorf("grant(%d, %d/%d) = %d, %v; want %d", c.tick, c.cur, c.max, got, err, c.want)
		}
	}
}

func TestPotionRejectsBadInput(t *testing.T) {
	ok := PotionDose{Max: 100, Ratio: 400, Ticks: 5, ItemRealm: num.RealmQiRefining, HolderRealm: num.RealmQiRefining}
	bad := []func(d *PotionDose){
		func(d *PotionDose) { d.Max = -1 },
		func(d *PotionDose) { d.Ratio = -1 },
		func(d *PotionDose) { d.Ratio = num.BPSScale + 1 },
		func(d *PotionDose) { d.Ticks = 0 },
		func(d *PotionDose) { d.Bonus = -1 },
		func(d *PotionDose) { d.ItemRealm = 3 },
		func(d *PotionDose) { d.HolderRealm = 0 },
	}
	for i, m := range bad {
		d := ok
		m(&d)
		if _, err := PotionTotal(d); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("case %d: err %v, want ErrInvalidInput", i, err)
		}
	}
	total, _ := PotionTotal(ok)
	for _, k := range []int{0, 6} {
		if _, err := PotionTickAt(total, k, 5); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("tick %d of 5: err %v, want ErrInvalidInput", k, err)
		}
	}
	for _, g := range [][3]int64{{-1, 0, 10}, {1, 11, 10}, {1, -1, 10}} {
		if _, err := PotionGrant(g[0], g[1], g[2]); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("grant %v: err %v, want ErrInvalidInput", g, err)
		}
	}
}
