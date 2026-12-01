package main

import (
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// loopStalled is a map loop whose latest tick is older than loopStaleAfter.
const loopStalled loopState = "stalled"

// loopStaleAfter is how long a running loop may go without a tick before
// /healthz reports it stalled (engineering value: 100 ticks at 20 Hz).
const loopStaleAfter = 5 * time.Second

// loopStates is each map loop's /healthz state from the world's loop
// metrics (world.Service.LoopMetrics): stopped while the world is not
// running or the map has no loop, stalled when its latest tick (Tick.At,
// which follows the platform clock, DEC-2026-142③) is more than
// loopStaleAfter behind nowMs, running otherwise (a loop that has not
// ticked yet included).
func loopStates(up bool, ids []string, lm map[port.MapID]zone.Metrics, nowMs int64) []mapState {
	out := make([]mapState, 0, len(ids))
	for _, id := range ids {
		out = append(out, mapState{MapID: id, State: loopStateOf(up, lm, id, nowMs)})
	}
	return out
}

func loopStateOf(up bool, lm map[port.MapID]zone.Metrics, id string, nowMs int64) loopState {
	m, ok := lm[port.MapID(id)]
	switch {
	case !up || !ok:
		return loopStopped
	case m.Ticks > 0 && nowMs-int64(m.LastAt) > loopStaleAfter.Milliseconds():
		return loopStalled
	default:
		return loopRunning
	}
}
