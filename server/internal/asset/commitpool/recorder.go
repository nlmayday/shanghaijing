package commitpool

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// StageRecorder keeps the stage histograms of asset commands that run
// outside the pool (总指挥 2026-12-31: the ground pickup path, asset/loot),
// with the pool's buckets and stage meanings (README "资产命令分阶段耗时").
// The pool lists it under its name in Latency.Paths (Deps.Paths). Safe for
// concurrent use; recording allocates nothing; a nil recorder records
// nothing.
type StageRecorder struct{ h stageHists }

// Queue records the time from leaving the map loop to the work starting.
func (r *StageRecorder) Queue(d time.Duration) {
	if r != nil {
		r.h.queue.record(d)
	}
}

// Exec records one executor call.
func (r *StageRecorder) Exec(d time.Duration) {
	if r != nil {
		r.h.exec.record(d)
	}
}

// Transaction records the business transaction stages the executor
// reached (tx.Reply.Stages).
func (r *StageRecorder) Transaction(st tx.Stages) {
	if r != nil {
		r.h.transaction(st)
	}
}

// Total records the time from leaving the map loop to the answer.
func (r *StageRecorder) Total(d time.Duration) {
	if r != nil {
		r.h.total.record(d)
	}
}

// Snapshot copies the histograms (zero for a nil recorder).
func (r *StageRecorder) Snapshot() StageLatency {
	if r == nil {
		return StageLatency{}
	}
	return r.h.snapshot()
}

// namedPath is one recorder the pool lists.
type namedPath struct {
	name string
	rec  *StageRecorder
}

// checkPaths copies the named recorders: each needs a recorder and a name
// that is neither empty nor an asset operation's (both are listed together
// under operations).
func checkPaths(paths map[string]*StageRecorder) ([]namedPath, error) {
	out := make([]namedPath, 0, len(paths))
	for name, rec := range paths {
		switch {
		case rec == nil:
			return nil, fmt.Errorf("commitpool: path %q has no recorder", name)
		case strings.TrimSpace(name) == "":
			return nil, errors.New("commitpool: path without a name")
		}
		if _, isOp := pb.AssetOperation_value["ASSET_OPERATION_"+name]; isOp {
			return nil, fmt.Errorf("commitpool: path %q is an asset operation's name", name)
		}
		out = append(out, namedPath{name: name, rec: rec})
	}
	return out, nil
}

// pathsSnapshot lists the paths that recorded at least once.
func pathsSnapshot(paths []namedPath) map[string]StageLatency {
	out := map[string]StageLatency{}
	for _, p := range paths {
		if snap := p.rec.Snapshot(); snap.Total.Count > 0 || snap.Exec.Count > 0 {
			out[p.name] = snap
		}
	}
	return out
}
