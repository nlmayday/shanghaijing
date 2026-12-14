package shop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/persist/buybackdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// TxBeginner opens the expiry's transactions (the pool).
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// ExpirerDeps are the expiry sweep's collaborators. Batch and Interval are
// the asset kernel's cleanup cadence (ASSET-TX-V1 cleanup_batch_count,
// cleanup_interval_ms): the buyback expiry is no game value of its own,
// the entries carry their absolute expiry.
type ExpirerDeps struct {
	Pool       TxBeginner
	Clock      clock.Clock
	IDs        id.Generator
	Events     telemetry.Emitter
	ConfigHash func() string
	Batch      int
	Interval   time.Duration
	Log        *slog.Logger
}

// Expirer closes buyback entries past their expiry (24 §8.2, 05_technology/02
// §8): each in its own transaction keyed by the entry, as the ground expiry
// is (asset/loot Expire): the entry is locked and re-checked at the commit
// time — still available and expires_at ≤ now — then it ends
// EXPIRED_SALVAGED (EXPIRED) and only then is its instance destroyed. An
// entry bought back or evicted meanwhile is left alone, so a sweep and a
// buyback never both close it. The sweep runs on the server clock; a
// maintenance window does not extend an expiry (24 §8.2).
type Expirer struct{ d ExpirerDeps }

// NewExpirer checks the parts.
func NewExpirer(d ExpirerDeps) (*Expirer, error) {
	if d.Pool == nil || d.Clock == nil || d.IDs == nil || d.Events == nil || d.ConfigHash == nil || d.Batch < 1 ||
		d.Interval <= 0 {
		return nil, errors.New("shop: NewExpirer needs a pool, clock, IDs, events, config hash and a positive batch and interval")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Expirer{d: d}, nil
}

// Sweep closes every entry due at the clock's now, one batch query at a
// time until a short batch, and returns how many it closed.
func (x *Expirer) Sweep(ctx context.Context) (int, error) {
	total := 0
	for {
		ids, err := x.due(ctx)
		if err != nil {
			return total, err
		}
		for _, id := range ids {
			closed, err := x.expire(ctx, id)
			if err != nil {
				return total, err
			}
			if closed {
				total++
			}
		}
		if len(ids) < x.d.Batch {
			return total, nil
		}
	}
}

func (x *Expirer) due(ctx context.Context) ([]int64, error) {
	txn, err := x.d.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("shop: buyback expiry: %w", err)
	}
	defer func() { _ = txn.Rollback(ctx) }()
	return buybackdb.Due(ctx, txn, x.d.Clock.Now(), x.d.Batch)
}

// expire closes one entry if it is still due; false when it was not.
func (x *Expirer) expire(ctx context.Context, entryID int64) (bool, error) {
	txn, err := x.d.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("shop: buyback expiry %d: %w", entryID, err)
	}
	defer func() { _ = txn.Rollback(ctx) }()
	e, found, err := buybackdb.LockAny(ctx, txn, entryID)
	now := x.d.Clock.Now()
	if err != nil || !found || e.State != buybackdb.StateAvailable || now.Before(e.ExpiresAt) {
		return false, err
	}
	key := "buyback-expire:" + strconv.FormatInt(entryID, 10)
	op := &instance.Op{RequestID: key, RootEventID: key, BusinessType: businessExpire,
		BusinessID: strconv.FormatInt(entryID, 10), ConfigHash: x.d.ConfigHash(), Character: e.Character, Now: now,
		IDs: x.d.IDs}
	if err := salvage(ctx, itemdb.New(txn), txn, op, e, buybackdb.ReasonExpired); err != nil {
		return false, err
	}
	if err := txn.Commit(ctx); err != nil {
		return false, fmt.Errorf("shop: buyback expiry %d: commit: %w", entryID, err)
	}
	for _, ev := range op.Events() {
		if err := x.d.Events.Emit(ev); err != nil {
			x.d.Log.Warn("buyback expiry event not emitted", slog.Int64("buyback_entry_id", entryID),
				slog.String("error", err.Error()))
		}
	}
	return true, nil
}

// Run sweeps every Interval until ctx ends; a failed sweep is logged and
// retried at the next tick.
func (x *Expirer) Run(ctx context.Context) {
	t := time.NewTicker(x.d.Interval)
	defer t.Stop()
	for {
		if n, err := x.Sweep(ctx); err != nil {
			x.d.Log.Warn("buyback expiry sweep failed", slog.Int("closed", n), slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
