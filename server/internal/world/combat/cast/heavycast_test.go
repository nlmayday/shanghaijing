package cast_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Entry.HeavyCast is precomputed at bind: true for a skill tagged
// feel.hit_heavy or budget.heavy_burst (the CFG-X-SKILL-TELEGRAPH heavy
// tags), false otherwise. Entry.Heavy stays the hit-feel tag alone.
func TestEntryHeavyCast(t *testing.T) {
	for _, c := range []struct {
		id        build.SkillID
		heavyCast bool
		heavyFeel bool
	}{
		{"qmj_s2", true, true},   // feel.hit_heavy (+ displacement)
		{"bcd_d1", true, false},  // budget.heavy_burst only
		{"qmj_s1", true, true},   // both
		{"qmj_a0", false, false}, // plain
	} {
		en, ok := book(t).Entry(c.id)
		if !ok {
			t.Fatalf("no entry %s", c.id)
		}
		if en.HeavyCast != c.heavyCast || en.Heavy != c.heavyFeel {
			t.Errorf("%s: HeavyCast %v Heavy %v, want %v %v", c.id, en.HeavyCast, en.Heavy, c.heavyCast, c.heavyFeel)
		}
	}
}
