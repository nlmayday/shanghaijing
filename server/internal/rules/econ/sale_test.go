package econ

import (
	"errors"
	"testing"
)

// The NPC sale settles the liability accrued at generation, never a
// recomputed price; tutorial gear sells for 0; the buyback price is the
// sale proceeds, without a fee (24 §7.1, §8.2; 00 §3 note; ISS-292).
func TestSaleProceedsAndBuybackPrice(t *testing.T) {
	cases := []struct {
		name        string
		liability   int64
		entitlement bool
		want        int64
	}{
		{"base piece settles its liability", 2, false, 2},
		{"liability 1", 1, false, 1},
		{"tutorial gear is worth 0", 2, true, 0},
		{"no liability (GM rows before 00031)", 0, false, 0},
	}
	for _, c := range cases {
		got, err := SaleProceeds(c.liability, c.entitlement)
		if err != nil || got != c.want {
			t.Errorf("%s: SaleProceeds = %d, %v; want %d", c.name, got, err, c.want)
		}
		if bb := BuybackPrice(got); bb != got {
			t.Errorf("%s: BuybackPrice(%d) = %d, want the proceeds", c.name, got, bb)
		}
	}
	if _, err := SaleProceeds(-1, false); !errors.Is(err, ErrBadInput) {
		t.Errorf("negative liability: %v, want ErrBadInput", err)
	}
}
