package econ

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// 24 §6.1: 传送费 = ceil(base × r_destination); the table there lists
// 50, 71, 100, 142, 200 for base 50 and the five region multipliers.
func TestTeleportFee(t *testing.T) {
	cases := []struct {
		r    num.RealmRadicand
		want int64
	}{
		{num.RealmQiRefining, 50}, {num.RealmFoundation, 71}, {num.RealmCoreFormation, 100},
		{num.RealmNascentSoul, 142}, {num.RealmSpiritTransformation, 200},
	}
	for _, c := range cases {
		got, err := TeleportFee(50, c.r)
		if err != nil || got != c.want {
			t.Errorf("TeleportFee(50, %d) = %d, %v; want %d", c.r, got, err, c.want)
		}
	}
}

func TestTeleportFeeRejectsBadInput(t *testing.T) {
	if _, err := TeleportFee(-1, num.RealmQiRefining); err == nil {
		t.Error("negative base accepted")
	}
	if _, err := TeleportFee(50, num.RealmRadicand(3)); err == nil {
		t.Error("radicand 3 accepted")
	}
}
