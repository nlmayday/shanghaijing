package tx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Purger deletes expired result rows (persist/requestdb implements it).
type Purger interface {
	// PurgeExpired deletes at most limit result rows of scope whose
	// retain_until is before cutoff and returns how many it deleted.
	PurgeExpired(ctx context.Context, s Scope, cutoff time.Time, limit int) (int, error)
}

// Cleaner deletes stored results past their retention (ISS-245,
// DEC-2026-168①): rows of asset_requests and account_asset_requests whose
// retain_until is before the platform clock's now, in batches so no
// statement holds many rows. A result past its retention is no longer
// queryable; a request_id that old is never reused by the client.
type Cleaner struct {
	p        Purger
	clk      clock.Clock
	batch    int
	interval time.Duration
	log      *slog.Logger
}

// NewCleaner checks the parts; batch and interval come from ASSET-TX-V1.
func NewCleaner(p Purger, clk clock.Clock, batch int, interval time.Duration, log *slog.Logger) (*Cleaner, error) {
	if p == nil || clk == nil || batch < 1 || interval <= 0 {
		return nil, errors.New("tx: NewCleaner needs a store, a clock, a positive batch and interval")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Cleaner{p: p, clk: clk, batch: batch, interval: interval, log: log}, nil
}

// RunOnce deletes every row expired at the clock's now, one batch per
// statement until a short batch, and returns how many were deleted.
func (c *Cleaner) RunOnce(ctx context.Context) (int, error) {
	cutoff := c.clk.Now()
	total := 0
	for _, s := range []Scope{ScopeCharacter, ScopeAccount} {
		for {
			n, err := c.p.PurgeExpired(ctx, s, cutoff, c.batch)
			total += n
			if err != nil {
				return total, fmt.Errorf("tx: purge expired %s results: %w", s, err)
			}
			if n < c.batch {
				break
			}
		}
	}
	return total, nil
}

// Run cleans every interval until ctx ends; failures are logged and retried
// at the next interval.
func (c *Cleaner) Run(ctx context.Context) {
	t := time.NewTicker(c.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := c.RunOnce(ctx)
			if err != nil && ctx.Err() == nil {
				c.log.WarnContext(ctx, "asset results clean-up failed", slog.Int("deleted", n), slog.String("error", err.Error()))
				continue
			}
			if n > 0 {
				c.log.InfoContext(ctx, "asset results cleaned up", slog.Int("deleted", n))
			}
		}
	}
}
