package tx

import (
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// ParamSet is the parameter set of the executor and the map-loop asset
// gateway (data/config/account/params/ASSET-TX-V1.yaml).
const ParamSet = "ASSET-TX-V1"

// Params are ASSET-TX-V1: the executor's Config (asset_tx.commit_timeout_ms,
// 05_technology/01 §4.1; asset_tx.result_retain_ms, DEC-2026-168①) plus the
// commit pool, the unknown-result queries and the expired-result clean-up
// (placeholders, P2-B04).
type Params struct {
	Config Config
	// Workers and QueueCap are the commit pool's goroutines and queue length
	// (asset_tx.commit_workers_count, commit_queue_count).
	Workers  int
	QueueCap int
	// UnknownAttempts and UnknownBackoff: how often and how far apart an
	// UNKNOWN commit is queried by request_id before UNKNOWN is answered
	// (asset_tx.unknown_query_attempts_count, unknown_query_backoff_ms).
	UnknownAttempts int
	UnknownBackoff  time.Duration
	// CleanupInterval and CleanupBatch: how often expired results are
	// deleted and how many rows one statement deletes
	// (asset_tx.cleanup_interval_ms, cleanup_batch_count).
	CleanupInterval time.Duration
	CleanupBatch    int
}

// BindParams reads ASSET-TX-V1 from the loaded configuration.
func BindParams(src bind.Source) (Params, error) {
	r := bind.Resolver{Src: src}
	var err error
	ms := func(key string) time.Duration {
		if err != nil {
			return 0
		}
		var v int64
		v, err = r.Millis("param:" + ParamSet + "/" + key)
		return time.Duration(v) * time.Millisecond
	}
	count := func(key string) int {
		if err != nil {
			return 0
		}
		var v int64
		v, err = r.Int("param:" + ParamSet + "/" + key)
		return int(v)
	}
	p := Params{
		Config:          Config{CommitTimeout: ms("asset_tx.commit_timeout_ms"), ResultRetention: ms("asset_tx.result_retain_ms")},
		Workers:         count("asset_tx.commit_workers_count"),
		QueueCap:        count("asset_tx.commit_queue_count"),
		UnknownAttempts: count("asset_tx.unknown_query_attempts_count"),
		UnknownBackoff:  ms("asset_tx.unknown_query_backoff_ms"),
		CleanupInterval: ms("asset_tx.cleanup_interval_ms"),
		CleanupBatch:    count("asset_tx.cleanup_batch_count"),
	}
	if err != nil {
		return Params{}, fmt.Errorf("tx: %s: %w", ParamSet, err)
	}
	return p, p.Validate()
}

// Validate rejects parameters the executor cannot run with.
func (p Params) Validate() error {
	c := p.Config
	if c.CommitTimeout <= 0 || c.ResultRetention <= c.CommitTimeout || p.Workers < 1 || p.QueueCap < 1 ||
		p.UnknownAttempts < 0 || p.UnknownBackoff <= 0 || p.CleanupInterval <= 0 || p.CleanupBatch < 1 {
		return fmt.Errorf("tx: %s out of range: %+v", ParamSet, p)
	}
	return nil
}
