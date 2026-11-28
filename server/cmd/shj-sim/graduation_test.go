package main

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// P0-D14: graduation and economy run on the formal configuration and print
// deterministic reports.
func TestD14Commands(t *testing.T) {
	cases := map[string][]string{
		"graduation": {"graduation", "档位周期", "-samples", gradSamples},
		"economy":    {"economy", "灵石账本"},
		"conds":      {"graduation-conds", "条件拆解", "-samples", "20"},
	}
	for name, c := range cases {
		args := append([]string{c[0], "-seed", "3"}, c[2:]...)
		a, code := run(t, args...)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, a)
		}
		if !strings.Contains(a, c[1]) {
			t.Errorf("%s report lacks %q", name, c[1])
		}
		b, _ := run(t, args...)
		if sim.StripGenerated(a) != sim.StripGenerated(b) {
			t.Errorf("%s: two runs differ", name)
		}
	}
}

// With an override the graduation report lists the before and after of
// every band and flow (BG-10: 装备抽取率 2% → 3%).
func TestGraduationOverrideDiff(t *testing.T) {
	out, code := run(t, "graduation", "-samples", gradSamples, "-override", "param:LOOT-LOOT-PROFILES-V1/normal.equip_bps=300")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{"参数覆盖前后差异", "G1.zhuji.p50_hours", "G3.huashen.spirit_stone.minted"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q", want)
		}
	}
}
