package timelinetest

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
)

// The loader turns the timeline testdata into valid parameters, the
// standard anchor and the eight formal manuals with their bars and
// mechanics.
func TestLoad(t *testing.T) {
	p, a := Kernel(t, "../testdata")
	if p.Step != 50 || a.HP != 2000 || a.K != 100 || a.BasicInterval != 1000 {
		t.Fatalf("kernel step %d anchor %+v", p.Step, a)
	}
	ms := Manuals(t, "../testdata")
	du := ms["bcd_du"]
	// 毒蚀 ticks; the in_poison_field mark comes first since bcd_a1 carries
	// its own TAG row (P2-F03, the P2-A04 request).
	poison := slices.IndexFunc(du.Mechanics.Resources, func(r timeline.ResourceDef) bool { return r.Status == "poison_dot" })
	if len(du.Bar) != 3 || len(du.Mechanics.Resources) != 2 || poison < 0 || du.Mechanics.Resources[poison].TickInterval != 1000 ||
		du.AssumeTarget[0] != "in_poison_field" {
		t.Fatalf("毒经 %+v", du)
	}
	if c, ok := du.Skill("bcd_d1"); !ok || c.Cost != 9 || c.Windup != 300 {
		t.Fatalf("bcd_d1 %+v %v", c, ok)
	}
	if c, ok := du.Skill("bcd_a0"); !ok || c.Cooldown != 1000 {
		t.Fatalf("basic %+v %v", c, ok)
	}
	if _, ok := du.Skill("NOPE"); ok {
		t.Fatal("unknown skill found")
	}
	qi, feng, xue := ms["wly_qi"], ms["wly_feng"], ms["zyw_xue"]
	if len(feng.Mechanics.Distance) != 1 || feng.Distance != 5000 || feng.DummyInterval != 0 || xue.DummyInterval != DummySwing {
		t.Fatalf("御风 %+v (distance %d), 血煞 dummy %d", feng.Mechanics.Distance, feng.Distance, xue.DummyInterval)
	}
	if c, _ := qi.Skill("wly_q2"); c.Coefficient != 19500 {
		t.Fatalf("万灵同契 %+v", c)
	}
	if got := Woodpile(t, p, ms["qmj_sha"], 60_000, false); got < 1.8 || got > 1.9 {
		t.Fatalf("杀伐 60 s dummy %.4f", got)
	}
}
