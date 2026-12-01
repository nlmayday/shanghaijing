package qingming_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// 青冥剑阵 is a persistent ground zone (qmj_q2_field): it ticks once per
// full interval, the first tick one interval after the commit,
// floor(duration ÷ interval) ticks in all; a target leaving at 2.5 s takes
// 2 ticks (TC-DOT-001); periodic damage never crits.
func TestQingmingFieldTicksTCDOT001(t *testing.T) {
	field := configRow(t, "qmj_q2_field")
	every, dur := field.ms(t, "tick_interval_ms"), field.ms(t, "duration_ms")
	f := fixture(t, nil)
	me := caster(f, manualQing, "qmj_q2")
	stay, leave := dummy(f, east(3000)), dummy(f, api.Vec2{X: origin.X + 3000, Y: origin.Y + 500})
	castAt(t, f, me, "qmj_q2", combattest.Aim{Point: east(3000)})
	committed := f.Now()
	f.Advance(2500)
	f.Move(leave, east(30_000))
	f.Advance(dur)

	ticks := func(target api.EntityID) []combattest.Hit {
		var out []combattest.Hit
		for _, h := range hitsBy(f, me, "qmj_q2") {
			if h.Report.Target == target {
				out = append(out, h)
			}
		}
		return out
	}
	st := ticks(stay)
	if want := int(dur / every); len(st) != want {
		t.Fatalf("staying target took %d ticks, want %d", len(st), want)
	}
	for i, h := range st {
		if want := committed + every*num.Millis(i+1); h.At != want {
			t.Fatalf("tick %d at %d, want %d", i+1, h.At, want)
		}
		if h.Report.Hit.Critical {
			t.Fatalf("tick %d crit", i+1)
		}
	}
	if got := len(ticks(leave)); got != 2 {
		t.Fatalf("target leaving at 2.5 s took %d ticks, want 2", got)
	}
}
