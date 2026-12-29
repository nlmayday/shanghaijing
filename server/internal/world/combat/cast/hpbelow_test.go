package cast

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The HP-share trigger condition (P2-F03b): TARGET_HP_BELOW_<percent>
// with a percent of 1–99 reads as basis points; anything else is 0 (the
// kernel then never lets a malformed threshold through).
func TestHPBelowOf(t *testing.T) {
	for cond, want := range map[string]num.BPS{
		"TARGET_HP_BELOW_30": 3000, "TARGET_HP_BELOW_1": 100, "TARGET_HP_BELOW_99": 9900,
		"TARGET_HP_BELOW_0": 0, "TARGET_HP_BELOW_100": 0, "TARGET_HP_BELOW_x": 0, "TARGET_HP_BELOW_": 0,
		"HP_BELOW_30": 0, "TARGET_HAS_FLAW": 0, "": 0,
	} {
		if got := hpBelowOf(cond); got != want {
			t.Errorf("hpBelowOf(%q) = %d, want %d", cond, got, want)
		}
	}
	defs := effectDefs(map[string]map[string]any{"x": {"trigger": map[string]any{"event": "HEAL", "condition": "TARGET_HP_BELOW_30"}}})
	if tr := defs["x"].Trigger; tr.Event != "HEAL" || tr.HPBelow != 3000 {
		t.Fatalf("trigger %+v", tr)
	}
}
