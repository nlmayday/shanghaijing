package econ

import (
	"errors"
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// 24 §2, §3.1, §3.2: 价格统一 ceil(基础价格×r)。归血散基础价 10 按一至五阶为
// 10/15/20/29/40；补差材料基础价 25 按五区为 25/36/50/71/100。
func TestShopUnitPrice(t *testing.T) {
	realms := []num.RealmRadicand{num.RealmQiRefining, num.RealmFoundation, num.RealmCoreFormation,
		num.RealmNascentSoul, num.RealmSpiritTransformation}
	cases := []struct {
		base int64
		want []int64
	}{
		{10, []int64{10, 15, 20, 29, 40}},
		{25, []int64{25, 36, 50, 71, 100}},
		{15, []int64{15, 22, 30, 43, 60}},
		{0, []int64{0, 0, 0, 0, 0}},
	}
	for _, c := range cases {
		for i, r := range realms {
			got, err := ShopUnitPrice(c.base, r)
			if err != nil || got != c.want[i] {
				t.Errorf("ShopUnitPrice(%d, %d) = %d, %v; want %d", c.base, r, got, err, c.want[i])
			}
		}
	}
}

func TestShopUnitPriceRejectsBadInput(t *testing.T) {
	if _, err := ShopUnitPrice(-1, num.RealmQiRefining); err == nil {
		t.Error("negative base accepted")
	}
	if _, err := ShopUnitPrice(10, num.RealmRadicand(3)); err == nil {
		t.Error("radicand 3 accepted")
	}
}

// The total is the integer product unit × quantity (asset_views.proto
// ShopOffer: expected_price = unit_price × quantity); an overflow or a
// non-positive quantity is refused, never wrapped.
func TestShopTotal(t *testing.T) {
	if got, err := ShopTotal(15, 30); err != nil || got != 450 {
		t.Errorf("ShopTotal(15, 30) = %d, %v", got, err)
	}
	if got, err := ShopTotal(0, 3); err != nil || got != 0 {
		t.Errorf("ShopTotal(0, 3) = %d, %v", got, err)
	}
	for _, c := range [][2]int64{{10, 0}, {10, -1}, {-1, 2}, {math.MaxInt64 / 2, 3}} {
		if _, err := ShopTotal(c[0], c[1]); !errors.Is(err, ErrBadInput) {
			t.Errorf("ShopTotal(%d, %d) error %v, want ErrBadInput", c[0], c[1], err)
		}
	}
}
