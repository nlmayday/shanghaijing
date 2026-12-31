package gmapi

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// AssetMetricsPath is the read-only asset command latency endpoint on the
// GM port (总指挥 2026-12-31): per-stage histograms of the commit pool.
// GET with the GM key, no session headers, served even when debug
// commands are disabled; like LoopMetricsPath.
const AssetMetricsPath = "/gm/v1/asset-metrics"

// AssetLatencySource exports the asset command latency histograms
// (commitpool.Pool; with the paths outside the pool, Latency.Paths).
type AssetLatencySource interface {
	Latency() commitpool.Latency
}

// serveAssets answers AssetMetricsPath: GM key required, GET only.
func (s *DebugServer) serveAssets(w http.ResponseWriter, r *http.Request) {
	switch {
	case s.cfg.Assets == nil:
		writeError(w, http.StatusNotFound, port.Errorf(pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED, "no asset metrics source"))
	case r.Method != http.MethodGet:
		writeError(w, http.StatusMethodNotAllowed, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "GET only"))
	case !s.keyOK(r.Header.Get(HeaderGMKey)):
		writeError(w, http.StatusUnauthorized, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "missing or wrong GM key"))
	default:
		body, err := json.Marshal(assetsReply(s.cfg.Assets.Latency()))
		if err != nil {
			writeError(w, http.StatusInternalServerError, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "encode asset metrics"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
}

// assetMetricsReply is the endpoint's JSON body. Durations are integer
// microseconds; hist[i] counts commands within bucket_bounds_us[i] (the
// last entry is the open bucket).
type assetMetricsReply struct {
	BucketBoundsUs []int64          `json:"bucket_bounds_us"`
	Stages         assetStages      `json:"stages"`
	Operations     []assetOperation `json:"operations"`
}

type assetOperation struct {
	Operation string      `json:"operation"` // AssetOperation name without its prefix
	Stages    assetStages `json:"stages"`
}

type assetStages struct {
	Queue  assetHist `json:"queue"`
	Begin  assetHist `json:"begin"`
	Lock   assetHist `json:"lock"`
	DB     assetHist `json:"db"`
	Commit assetHist `json:"commit"`
	Exec   assetHist `json:"exec"`
	Total  assetHist `json:"total"`
}

type assetHist struct {
	Count uint64   `json:"count"`
	SumUs int64    `json:"sum_us"`
	MaxUs int64    `json:"max_us"`
	P50Us int64    `json:"p50_us"`
	P95Us int64    `json:"p95_us"`
	P99Us int64    `json:"p99_us"`
	Hist  []uint64 `json:"hist"`
}

func assetsReply(l commitpool.Latency) assetMetricsReply {
	out := assetMetricsReply{BucketBoundsUs: make([]int64, 0, len(commitpool.LatencyBuckets)), Stages: stagesOf(l.All),
		Operations: make([]assetOperation, 0, len(l.ByOperation)+len(l.Paths))}
	for _, b := range commitpool.LatencyBuckets {
		out.BucketBoundsUs = append(out.BucketBoundsUs, micros(b))
	}
	for op, st := range l.ByOperation {
		out.Operations = append(out.Operations, assetOperation{
			Operation: strings.TrimPrefix(op.String(), "ASSET_OPERATION_"), Stages: stagesOf(st)})
	}
	// Paths outside the pool (LOOT_PICKUP) are listed by name beside the
	// operations; they are not in the top-level stages.
	for name, st := range l.Paths {
		out.Operations = append(out.Operations, assetOperation{Operation: name, Stages: stagesOf(st)})
	}
	sort.Slice(out.Operations, func(i, j int) bool { return out.Operations[i].Operation < out.Operations[j].Operation })
	return out
}

func stagesOf(s commitpool.StageLatency) assetStages {
	return assetStages{Queue: histOf(s.Queue), Begin: histOf(s.Begin), Lock: histOf(s.Lock), DB: histOf(s.DB),
		Commit: histOf(s.Commit), Exec: histOf(s.Exec), Total: histOf(s.Total)}
}

func histOf(h commitpool.Histogram) assetHist {
	return assetHist{Count: h.Count, SumUs: micros(h.Sum), MaxUs: micros(h.Max), P50Us: micros(h.P50),
		P95Us: micros(h.P95), P99Us: micros(h.P99), Hist: append([]uint64(nil), h.Hist[:]...)}
}
