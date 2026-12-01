package zone_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Handing queued commands to the stepper allocates nothing (AGENTS.md §5
// hot path; BenchmarkZoneTick showed one allocation per command).
func TestZoneCommandsAllocateNothing(t *testing.T) {
	clk := &manualClock{now: epoch}
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 1024}, clk, nopStepper{})
	if err != nil {
		t.Fatal(err)
	}
	cmds := make([]port.Command, 200)
	for i := range cmds {
		cmds[i] = cmd(port.CharacterID(i+1), 1)
	}
	allocs := testing.AllocsPerRun(100, func() {
		for _, c := range cmds {
			if err := z.Post(c); err != nil {
				t.Fatal(err)
			}
		}
		clk.now = clk.now.Add(z.Interval())
		z.Pump()
	})
	if allocs != 0 {
		t.Fatalf("a tick of %d commands: %.1f allocs", len(cmds), allocs)
	}
}
