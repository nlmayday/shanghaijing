package gmapi

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// serveLoops answers LoopMetricsPath: GM key required, GET only.
func (s *DebugServer) serveLoops(w http.ResponseWriter, r *http.Request) {
	switch {
	case s.cfg.Loops == nil:
		writeError(w, http.StatusNotFound, port.Errorf(pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED, "no loop metrics source"))
	case r.Method != http.MethodGet:
		writeError(w, http.StatusMethodNotAllowed, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "GET only"))
	case !s.keyOK(r.Header.Get(HeaderGMKey)):
		writeError(w, http.StatusUnauthorized, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "missing or wrong GM key"))
	default:
		body, err := json.Marshal(loopsReply(s.cfg.Loops.LoopMetrics()))
		if err != nil {
			writeError(w, http.StatusInternalServerError, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "encode loop metrics"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
}

func loopsReply(in map[port.MapID]zone.Metrics) loopMetricsReply {
	out := loopMetricsReply{TickBucketsUs: make([]int64, 0, len(zone.TickBuckets)), Maps: make([]loopMetric, 0, len(in))}
	for _, b := range zone.TickBuckets {
		out.TickBucketsUs = append(out.TickBucketsUs, micros(b))
	}
	for id, m := range in {
		out.Maps = append(out.Maps, loopMetric{MapID: string(id), Ticks: m.Ticks, LastTickUs: micros(m.LastTick), MaxTickUs: micros(m.MaxTick),
			P50Us: micros(m.P50), P95Us: micros(m.P95), P99Us: micros(m.P99), TickHist: m.TickHist, Overruns: m.Overruns, Lag: m.Lag,
			QueueLen: m.QueueLen, QueueCap: m.QueueCap, Rejected: m.Rejected, LastAtUnixMs: int64(m.LastAt), Players: m.Players, Monsters: m.Monsters})
	}
	sort.Slice(out.Maps, func(i, j int) bool { return out.Maps[i].MapID < out.Maps[j].MapID })
	return out
}

func micros(d time.Duration) int64 { return d.Microseconds() }

// LoopMetricsPath is the read-only per-map loop metrics endpoint on the GM
// port (A.md request 2026-12-01, P1-D13): GET with the GM key, no session
// headers, served even when debug commands are disabled.
const LoopMetricsPath = "/gm/v1/loop-metrics"

// LoopSource exports per-map loop metrics (world.Service.LoopMetrics).
type LoopSource interface {
	LoopMetrics() map[port.MapID]zone.Metrics
}

// loopMetricsReply is the endpoint's JSON body. Durations are integer
// microseconds; TickHist[i] counts ticks within TickBucketsUs[i] (the last
// entry is the open bucket).
type loopMetricsReply struct {
	TickBucketsUs []int64      `json:"tick_buckets_us"`
	Maps          []loopMetric `json:"maps"`
}

type loopMetric struct {
	MapID        string                       `json:"map_id"`
	Ticks        uint64                       `json:"ticks"`
	LastTickUs   int64                        `json:"last_tick_us"`
	MaxTickUs    int64                        `json:"max_tick_us"`
	P50Us        int64                        `json:"p50_us"`
	P95Us        int64                        `json:"p95_us"`
	P99Us        int64                        `json:"p99_us"`
	TickHist     [zone.TickBucketCount]uint64 `json:"tick_hist"`
	Overruns     uint64                       `json:"overruns"`
	Lag          uint64                       `json:"lag"`
	QueueLen     int                          `json:"queue_len"`
	QueueCap     int                          `json:"queue_cap"`
	Rejected     uint64                       `json:"rejected"`
	LastAtUnixMs int64                        `json:"last_at_unix_ms"`
	Players      int                          `json:"players"`
	Monsters     int                          `json:"monsters"`
}
