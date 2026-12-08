package item

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// AffixExcluded applies the exclusion groups as generation does: at most Max
// members per piece, no limit in CoexistOnly slots (06_data/04 §6.3).
func TestAffixExcluded(t *testing.T) {
	p := Params{Exclusions: []ExclusionRow{{Group: "g", Max: 1, Members: []build.AffixID{"a", "b"},
		CoexistOnly: []build.SlotID{"ring"}}}}
	for name, c := range map[string]struct {
		slot   build.SlotID
		chosen []build.AffixID
		id     build.AffixID
		want   bool
	}{
		"first member":       {"weapon", nil, "a", false},
		"second member":      {"weapon", []build.AffixID{"a"}, "b", true},
		"coexist slot":       {"ring", []build.AffixID{"a"}, "b", false},
		"not a member":       {"weapon", []build.AffixID{"a"}, "c", false},
		"member after other": {"weapon", []build.AffixID{"c"}, "b", false},
	} {
		if got := AffixExcluded(p, c.slot, c.chosen, c.id); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
