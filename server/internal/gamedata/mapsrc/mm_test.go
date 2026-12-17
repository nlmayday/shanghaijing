package mapsrc

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// MM converts in base 10: values under one metre ("0.4" → "0400") must not
// be read as octal (found by P2-D18: the 0.4 m fence thickness came out as
// 256 mm, 0.9 m was rejected).
func TestMMSubMetre(t *testing.T) {
	for in, want := range map[string]int64{
		"0.4": 400, "0.05": 50, "0.9": 900, "0.008": 8, "-0.5": -500, "1.25": 1250, "12.5": 12500, "007.5": 7500,
	} {
		got, ok := MM(yamlx.Decimal(in))
		if !ok || got != want {
			t.Errorf("MM(%s) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, bad := range []string{"0.0001", "1.2.3", "x", "0x10"} {
		if _, ok := MM(yamlx.Decimal(bad)); ok {
			t.Errorf("MM(%s) accepted", bad)
		}
	}
}
