package main

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// /healthz takes each map's state from the loop metrics (P1-D11 request,
// DEC-2026-142④): a loop whose latest tick is too old is stalled.
func TestLoopStatesFromMetrics(t *testing.T) {
	const now = int64(1_800_000_000_000)
	lm := map[port.MapID]zone.Metrics{
		"w01": {Ticks: 40, LastAt: num.Millis(now - 50)},
		"w02": {Ticks: 40, LastAt: num.Millis(now - loopStaleAfter.Milliseconds() - 1)},
		"w03": {},
	}
	cases := []struct {
		name string
		up   bool
		want map[string]loopState
	}{
		{"running world", true, map[string]loopState{"w01": loopRunning, "w02": loopStalled, "w03": loopRunning, "w04": loopStopped}},
		{"stopped world", false, map[string]loopState{"w01": loopStopped, "w02": loopStopped, "w03": loopStopped, "w04": loopStopped}},
	}
	for _, c := range cases {
		got := loopStates(c.up, []string{"w01", "w02", "w03", "w04"}, lm, now)
		if len(got) != 4 {
			t.Fatalf("%s: %v", c.name, got)
		}
		for _, s := range got {
			if s.State != c.want[s.MapID] {
				t.Errorf("%s: %s is %s, want %s", c.name, s.MapID, s.State, c.want[s.MapID])
			}
		}
	}
	h := newHealth("b", "c", func() []mapState { return loopStates(true, []string{"w02"}, lm, now) })
	if rec, body := getHealth(t, h, "GET"); rec.Code != 503 || body["status"] != "degraded" {
		t.Errorf("stalled loop: %d %v", rec.Code, body)
	}
}
