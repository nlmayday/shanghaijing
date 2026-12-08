package assetinit

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// Spec is what a character starts with: container kinds with their
// capacities (IDs are assigned per call) and character-scope currencies.
type Spec struct {
	Containers []Container
	Currencies []string
}

// Backfill creates the initial assets of characters made before P2-B05 on
// their first entry (B.md P2-B05: 只补一次). It implements the commit pool's
// Ensurer.
type Backfill struct {
	pool *pgxpool.Pool
	ids  id.Generator
	clk  clock.Clock
	spec Spec
}

// NewBackfill returns a Backfill over pool.
func NewBackfill(pool *pgxpool.Pool, ids id.Generator, clk clock.Clock, spec Spec) *Backfill {
	return &Backfill{pool: pool, ids: ids, clk: clk, spec: spec}
}

// EnsureAssets inserts, in one transaction, whatever of the spec the
// character and its account do not have yet.
func (b *Backfill) EnsureAssets(ctx context.Context, character, account int64) error {
	cs := make([]Container, len(b.spec.Containers))
	for i, c := range b.spec.Containers {
		cs[i] = Container{ID: int64(b.ids.Next()), Kind: c.Kind, Capacity: c.Capacity}
	}
	ws := make([]Wallet, len(b.spec.Currencies))
	for i, cur := range b.spec.Currencies {
		ws[i] = Wallet{ID: int64(b.ids.Next()), Currency: cur}
	}
	err := pgx.BeginFunc(ctx, b.pool, func(tx pgx.Tx) error {
		_, err := Insert(ctx, tx, character, account, cs, ws, b.clk.Now())
		return err
	})
	if err != nil {
		return fmt.Errorf("assetinit: back-fill %d: %w", character, err)
	}
	return nil
}
