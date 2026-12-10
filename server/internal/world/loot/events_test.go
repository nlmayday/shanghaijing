package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

func fieldOf(ev telemetry.Event, name string) (telemetry.Field, bool) {
	for _, f := range ev.Fields {
		if f.Key == name {
			return f, true
		}
	}
	return telemetry.Field{}, false
}

// Every draw of a committed settlement emits loot.roll.started and
// loot.roll.resolved (06_data/03 §5), carrying the test mark of the
// owner's account (ISS-288: the source stays NATURAL), accepted by the
// event registry.
func TestRollEvents(t *testing.T) {
	_, r := repoConfig(t)
	var p = plan(t, r, engagement(1, "rare", 1))
	for death := uint64(2); len(dropsOf(p, "EQUIPMENT")) == 0; death++ {
		p = plan(t, r, engagement(death, "rare", 1))
	}
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []bool{false, true} {
		evs := RollEvents(Settled{Plan: p, TestMarked: test}, 77, 5000)
		if len(evs) != 2*len(p.Rolls) {
			t.Fatalf("%d events for %d draws", len(evs), len(p.Rolls))
		}
		sawTemplate := false
		for i := range evs {
			ev := evs[i]
			want := EventRollStarted
			if i%2 == 1 {
				want = EventRollResolved
			}
			if ev.Name != want || ev.TestMarked != test || ev.ServerTick != 77 || ev.OccurredUnixMs != 5000 ||
				ev.Character != ownerChar || ev.RootEventID != p.DeathEvent.RootEvent() {
				t.Fatalf("event %d = %+v", i, ev)
			}
			if f, ok := fieldOf(ev, "death_event_id"); !ok || f.Str != p.DeathEvent.String() {
				t.Fatalf("event %d death_event_id %+v", i, f)
			}
			if f, ok := fieldOf(ev, "result_template"); ok && f.Str != "" {
				sawTemplate = true
			}
			if err := reg.Validate(&ev); err != nil {
				t.Fatalf("event %d refused: %v", i, err)
			}
		}
		if !sawTemplate {
			t.Fatal("no resolved event names the equipment template")
		}
	}
}
