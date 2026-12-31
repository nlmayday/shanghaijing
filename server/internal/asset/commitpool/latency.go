package commitpool

import (
	"sync/atomic"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// LatencyBuckets are the upper bounds of the asset command latency
// histograms (engineering sizes, not gameplay values; 总指挥 2026-12-31).
// 100, 150, 200 and 300 ms split the range where load-test bots saw P50
// 98–147 ms and P99 227 ms; the last bucket has no upper bound.
var LatencyBuckets = [LatencyBucketCount - 1]time.Duration{
	500 * time.Microsecond, time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond,
	10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond,
	150 * time.Millisecond, 200 * time.Millisecond, 300 * time.Millisecond, 500 * time.Millisecond,
	time.Second, 2 * time.Second,
}

// LatencyBucketCount is the number of histogram buckets, the open last one
// included.
const LatencyBucketCount = 15

// Histogram is a point-in-time copy of one latency histogram. Hist[i]
// counts durations no longer than LatencyBuckets[i] and longer than the
// bound before; the last entry counts those longer than every bound. P50,
// P95 and P99 are nearest-rank over Hist: the upper bound of the bucket
// holding that rank, Max for the open bucket, 0 before any record.
type Histogram struct {
	Hist          [LatencyBucketCount]uint64
	Count         uint64
	Sum, Max      time.Duration
	P50, P95, P99 time.Duration
}

// StageLatency are the histograms of one set of asset commands, by stage
// (README "资产命令分阶段耗时" defines each). Queue, Exec and Total are
// recorded for every command a worker takes; Begin, Lock, DB and Commit
// only when the executor reached them (tx.Stages).
type StageLatency struct {
	Queue, Begin, Lock, DB, Commit, Exec, Total Histogram
}

// Latency are the asset command latency histograms since start: all
// commands, and per operation for the operations that ran at least one.
type Latency struct {
	All         StageLatency
	ByOperation map[pb.AssetOperation]StageLatency
	// Paths are the named recorders outside the pool (Deps.Paths: the
	// ground pickup, LOOT_PICKUP) that recorded at least once. They are
	// not part of All.
	Paths map[string]StageLatency
}

// histogram is one live latency histogram; record is safe for concurrent
// use and allocates nothing.
type histogram struct {
	counts [LatencyBucketCount]atomic.Uint64
	sumNs  atomic.Int64
	maxNs  atomic.Int64
}

func (h *histogram) record(d time.Duration) {
	h.counts[latencyBucket(d)].Add(1)
	h.sumNs.Add(int64(d))
	for {
		cur := h.maxNs.Load()
		if int64(d) <= cur || h.maxNs.CompareAndSwap(cur, int64(d)) {
			return
		}
	}
}

func latencyBucket(d time.Duration) int {
	for i, b := range LatencyBuckets {
		if d <= b {
			return i
		}
	}
	return LatencyBucketCount - 1
}

// snapshot copies the histogram. Concurrent records may land between the
// loads; each value is still a count some moment saw.
func (h *histogram) snapshot() Histogram {
	s := Histogram{Sum: time.Duration(h.sumNs.Load()), Max: time.Duration(h.maxNs.Load())}
	for i := range h.counts {
		s.Hist[i] = h.counts[i].Load()
		s.Count += s.Hist[i]
	}
	s.P50, s.P95, s.P99 = s.percentile(50), s.percentile(95), s.percentile(99)
	return s
}

// percentile is the nearest-rank q-th percentile (q in 1..100).
func (s *Histogram) percentile(q uint64) time.Duration {
	if s.Count == 0 {
		return 0
	}
	rank := (s.Count*q + 99) / 100 // ceil(count × q / 100)
	var seen uint64
	for i, n := range s.Hist {
		seen += n
		if seen >= rank && i < len(LatencyBuckets) {
			return LatencyBuckets[i]
		}
	}
	return s.Max
}

// stageHists are the live histograms of one set of commands.
type stageHists struct {
	queue, begin, lock, db, commit, exec, total histogram
}

func (s *stageHists) snapshot() StageLatency {
	return StageLatency{Queue: s.queue.snapshot(), Begin: s.begin.snapshot(), Lock: s.lock.snapshot(),
		DB: s.db.snapshot(), Commit: s.commit.snapshot(), Exec: s.exec.snapshot(), Total: s.total.snapshot()}
}

func (s *stageHists) transaction(st tx.Stages) {
	if st.HasBegin {
		s.begin.record(st.Begin)
	}
	if st.HasLock {
		s.lock.record(st.Lock)
	}
	if st.HasDB {
		s.db.record(st.DB)
	}
	if st.HasCommit {
		s.commit.record(st.Commit)
	}
}

// latency holds the live histograms. byOp is filled once in init (every
// known operation) and only read afterwards, so workers share it without
// a lock.
type latency struct {
	all  stageHists
	byOp map[pb.AssetOperation]*stageHists
}

func (l *latency) init() {
	l.byOp = make(map[pb.AssetOperation]*stageHists, len(pb.AssetOperation_name))
	for v := range pb.AssetOperation_name {
		if op := pb.AssetOperation(v); op != pb.AssetOperation_ASSET_OPERATION_UNSPECIFIED {
			l.byOp[op] = &stageHists{}
		}
	}
}

// each calls f on the all-commands histograms and on op's, if known.
func (l *latency) each(op pb.AssetOperation, f func(*stageHists)) {
	f(&l.all)
	if s := l.byOp[op]; s != nil {
		f(s)
	}
}

func (l *latency) snapshot() Latency {
	out := Latency{All: l.all.snapshot(), ByOperation: map[pb.AssetOperation]StageLatency{}}
	for op, s := range l.byOp {
		if snap := s.snapshot(); snap.Total.Count > 0 {
			out.ByOperation[op] = snap
		}
	}
	return out
}

// Latency returns the asset command latency histograms. Safe for
// concurrent use.
func (p *Pool) Latency() Latency {
	l := p.lat.snapshot()
	l.Paths = pathsSnapshot(p.paths)
	return l
}
