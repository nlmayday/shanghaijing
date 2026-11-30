package persist

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// SaveRetry is the runtime configuration of world-state save retries
// (P1-B09: "失败重试并告警"). It is engineering configuration, not a
// gameplay number.
type SaveRetry struct {
	Attempts int           // total tries, at least 1
	Backoff  time.Duration // wait before try n+1 is n × Backoff
}

// RetryingStateStore wraps a port.StateStore for the world's save workers:
// Save retries failures with a linear backoff, logs each failure as a
// warning and an exhausted save as an error, and counts the latter in
// Failures for alerting. Load is not retried: entering the world must fail
// at once when the database is down, never fall back to empty data.
type RetryingStateStore struct {
	inner port.StateStore
	cfg   SaveRetry
	log   log.Logger
	// Failures counts saves that failed after every attempt.
	Failures atomic.Int64
}

var _ port.StateStore = (*RetryingStateStore)(nil)

// NewRetryingStateStore validates cfg.
func NewRetryingStateStore(inner port.StateStore, cfg SaveRetry, logger log.Logger) (*RetryingStateStore, error) {
	if inner == nil || logger == nil || cfg.Attempts < 1 || cfg.Backoff < 0 {
		return nil, errors.New("persist: retrying state store: incomplete configuration")
	}
	return &RetryingStateStore{inner: inner, cfg: cfg, log: logger}, nil
}

// Load implements port.StateStore without retrying.
func (r *RetryingStateStore) Load(ctx context.Context, c port.CharacterID) (port.CharacterState, bool, error) {
	return r.inner.Load(ctx, c)
}

// Save implements port.StateStore with retries.
func (r *RetryingStateStore) Save(ctx context.Context, st port.CharacterState) (bool, error) {
	var err error
	for attempt := 1; attempt <= r.cfg.Attempts; attempt++ {
		var applied bool
		if applied, err = r.inner.Save(ctx, st); err == nil {
			return applied, nil
		}
		attrs := []slog.Attr{slog.Int64("character_id", int64(st.Character)), slog.Int("attempt", attempt),
			slog.Int64("snapshot_unix_ms", st.SnapshotUnixMs), slog.String("error", err.Error())}
		if attempt == r.cfg.Attempts {
			break
		}
		r.log.Warn(ctx, "world state save failed, retrying", attrs...)
		if werr := wait(ctx, time.Duration(attempt)*r.cfg.Backoff); werr != nil {
			err = werr
			break
		}
	}
	r.Failures.Add(1)
	r.log.Error(ctx, "world state save gave up", slog.Int64("character_id", int64(st.Character)),
		slog.Int64("snapshot_unix_ms", st.SnapshotUnixMs), slog.String("error", err.Error()))
	return false, fmt.Errorf("persist: save world state %d after %d attempts: %w", st.Character, r.cfg.Attempts, err)
}

func wait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
