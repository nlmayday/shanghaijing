package world

import (
	"testing"
)

// Service exports each map loop's metrics (DEC-2026-142④, P1-D11 and
// P1-D13 requests): ticks, the latest tick time and who is on the map.
func TestLoopMetricsPerMap(t *testing.T) {
	h := newHarness(t, newMemStore(), epoch)
	h.steps(3)
	m, ok := h.s.LoopMetrics()["w01"]
	if !ok {
		t.Fatalf("no w01 in %v", h.s.LoopMetrics())
	}
	if m.Ticks != 3 || int64(m.LastAt) != h.clk.Now().UnixMilli() {
		t.Fatalf("w01 ticks %d last at %d, want 3 at %d", m.Ticks, m.LastAt, h.clk.Now().UnixMilli())
	}
	if m.Players != 0 || m.Monsters == 0 {
		t.Fatalf("w01 before join: %d players %d monsters", m.Players, m.Monsters)
	}
	if _, err := h.join(1, "c1"); err != nil {
		t.Fatal(err)
	}
	h.step()
	if m := h.s.LoopMetrics()["w01"]; m.Players != 1 {
		t.Fatalf("w01 after join: %d players", m.Players)
	}
	if len(h.s.LoopMetrics()) != len(h.rt.order) {
		t.Fatalf("loop metrics for %d maps, runtime runs %d", len(h.s.LoopMetrics()), len(h.rt.order))
	}
}
