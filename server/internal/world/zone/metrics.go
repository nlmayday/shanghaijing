package zone

import (
	"sync/atomic"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// TickBuckets are the upper bounds of the tick duration histogram
// (engineering sizes, not gameplay values). 15 ms is the P1-G04 per-tick
// P99 line and 50 ms the 20 Hz budget; the last bucket has no upper bound.
// 11–14 ms are 1 ms apart so a P99 just under the line reads exactly
// (总指挥 2026-12-30, ISS-170: 100 players on w01 read as "10–15 ms").
// 17.5, 20 and 22.5 ms split 15–25 ms so a P99 near ISS-412's 25 ms
// trigger reads exactly (总指挥 2026-12-31).
var TickBuckets = [TickBucketCount - 1]time.Duration{
	100 * time.Microsecond, 250 * time.Microsecond, 500 * time.Microsecond,
	time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond,
	11 * time.Millisecond, 12 * time.Millisecond, 13 * time.Millisecond, 14 * time.Millisecond,
	15 * time.Millisecond, 17500 * time.Microsecond, 20 * time.Millisecond, 22500 * time.Microsecond,
	25 * time.Millisecond, 50 * time.Millisecond,
	100 * time.Millisecond, 250 * time.Millisecond,
}

// TickBucketCount is the number of histogram buckets, the open last one
// included.
const TickBucketCount = 20

// Census is optionally implemented by a Stepper that can count what is on
// its map; the loop asks it after every tick.
type Census interface {
	Population() (players, monsters int)
}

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
	// TickHist counts ticks by processing time: TickHist[i] holds the
	// ticks no longer than TickBuckets[i] and longer than the bucket
	// before; the last entry holds the ticks longer than every bound.
	TickHist [TickBucketCount]uint64
	// P50, P95 and P99 are tick processing time percentiles since start
	// (nearest rank over TickHist): the upper bound of the bucket holding
	// that rank, MaxTick for the open last bucket, 0 before any tick.
	P50, P95, P99 time.Duration
	// LastAt is the latest tick's Tick.At (Unix ms; 0 before any tick).
	LastAt num.Millis
	// Players and Monsters are on the map after the latest tick (Census;
	// 0 when the stepper does not count).
	Players, Monsters int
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
	hist     [TickBucketCount]atomic.Uint64
	lastAt   atomic.Int64
	players  atomic.Int64
	monsters atomic.Int64
}

// bucketOf is the histogram bucket of a tick that took d.
func bucketOf(d time.Duration) int {
	for i, b := range TickBuckets {
		if d <= b {
			return i
		}
	}
	return TickBucketCount - 1
}

// percentile is the nearest-rank q-th percentile (q in 1..100) of the
// histogram: the upper bound of the bucket holding that rank, longest for
// the open bucket, 0 for an empty histogram.
func percentile(h *[TickBucketCount]uint64, total, q uint64, longest time.Duration) time.Duration {
	if total == 0 {
		return 0
	}
	rank := (total*q + 99) / 100 // ceil(total × q / 100)
	var seen uint64
	for i, n := range h {
		seen += n
		if seen >= rank && i < len(TickBuckets) {
			return TickBuckets[i]
		}
	}
	return longest
}

// snapshot copies the live counters into a Metrics value.
func (c *counters) snapshot() Metrics {
	m := Metrics{
		Ticks:    c.ticks.Load(),
		LastTick: time.Duration(c.lastNs.Load()),
		MaxTick:  time.Duration(c.maxNs.Load()),
		Overruns: c.overruns.Load(),
		Lag:      c.lag.Load(),
		Rejected: c.rejected.Load(),
		LastAt:   num.Millis(c.lastAt.Load()),
		Players:  int(c.players.Load()),
		Monsters: int(c.monsters.Load()),
	}
	var total uint64
	for i := range c.hist {
		m.TickHist[i] = c.hist[i].Load()
		total += m.TickHist[i]
	}
	m.P50 = percentile(&m.TickHist, total, 50, m.MaxTick)
	m.P95 = percentile(&m.TickHist, total, 95, m.MaxTick)
	m.P99 = percentile(&m.TickHist, total, 99, m.MaxTick)
	return m
}
