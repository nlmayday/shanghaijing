package econ

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ShopUnitPrice is an NPC shop offer's unit price ceil(base × r)
// (02_requirements/24 §2: 价格统一 ceil(基础价格×r)). r is the offer's
// multiplier: a potion's own realm tier (r_item), or the shop's region for
// region materials, the return talisman and the help flare; never the
// character's realm or node. base is the configured base price.
func ShopUnitPrice(base int64, r num.RealmRadicand) (int64, error) {
	if base < 0 {
		return 0, fmt.Errorf("%w: shop base price %d is negative", ErrBadInput, base)
	}
	p, err := r.Scale(base, num.Ceil)
	if err != nil {
		return 0, fmt.Errorf("econ: shop unit price: %w", err)
	}
	return p, nil
}

// ShopTotal is the integer total unit × quantity of one purchase
// (asset_views.proto ShopOffer: expected_price = unit_price × quantity).
// A non-positive quantity, a negative unit or an overflow is refused.
func ShopTotal(unit, quantity int64) (int64, error) {
	switch {
	case quantity <= 0:
		return 0, fmt.Errorf("%w: shop quantity %d", ErrBadInput, quantity)
	case unit < 0:
		return 0, fmt.Errorf("%w: shop unit price %d", ErrBadInput, unit)
	case unit > 0 && quantity > math.MaxInt64/unit:
		return 0, fmt.Errorf("%w: shop total %d × %d overflows", ErrBadInput, unit, quantity)
	}
	return unit * quantity, nil
}
