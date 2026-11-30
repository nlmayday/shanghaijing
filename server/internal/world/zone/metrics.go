package zone

import (
	"sync/atomic"
	"time"
)

// Metrics is a point-in-time copy of a zone's loop metrics (NFR-OBS-002:
// tick duration and queue length). Safe to read from any goroutine.
type Metrics struct {
	Ticks    uint64        // ticks run since start
	LastTick time.Duration // processing time of the latest tick
	MaxTick  time.Duration // longest tick since start
	QueueLen int           // commands waiting now
	QueueCap int
	// Overruns counts ticks whose processing took longer than one tick
	// interval (backlog). Commands are never dropped because of it.
	Overruns uint64
	// Lag is how many ticks the latest Pump ran beyond the first one to
	// catch up with the clock (0 when the loop keeps pace).
	Lag uint64
	// Rejected counts Post calls refused with WORLD_BUSY.
	Rejected uint64
}

// counters are the loop's live metrics. The loop goroutine writes them
// (Post writes rejected); Metrics reads them from anywhere.
type counters struct {
	ticks    atomic.Uint64
	lastNs   atomic.Int64
	maxNs    atomic.Int64
	overruns atomic.Uint64
	lag      atomic.Uint64
	rejected atomic.Uint64
}
