package main

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// P0-D12, D13: loot, growth, ledger and repair-cap run on the formal
// configuration and print deterministic reports.
func TestD12D13Commands(t *testing.T) {
	cases := map[string][]string{
		"ledger":     {"ledger", "任务预算实际占用合计"},
		"repair-cap": {"repair-cap", "维修上限比值"},
		"growth":     {"growth", "化神圆满"},
		"loot":       {"loot", "99% 置信区间", "-samples", "20000"},
	}
	for name, c := range cases {
		args := append([]string{c[0], "-seed", "3"}, c[2:]...)
		a, code := run(t, args...)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, a)
		}
		if !strings.Contains(a, c[1]) {
			t.Errorf("%s report lacks %q:\n%s", name, c[1], a)
		}
		b, _ := run(t, args...)
		if sim.StripGenerated(a) != sim.StripGenerated(b) {
			t.Errorf("%s: two runs differ", name)
		}
	}
}
