// Package discoverydb is the per-character map discovery record: the
// PostgreSQL implementation of the world's port.MapDiscoveries over
// map_discoveries (00044), server/internal/persist/README.md §8.15
// (总指挥 2026-12-25, ISS-321: a map is discovered once entered).
//
// DiscoverMap is one statement, INSERT ... ON CONFLICT DO NOTHING: a map
// already recorded writes nothing and keeps its first discovered_at, so
// every repeat (each later entry, a rejoin, a concurrent write) is
// harmless. Discovery is not an asset: no request ID, no ledger, no
// domain event.
package discoverydb

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

const sqlForeignKeyViolation = "23503"

// Store implements port.MapDiscoveries.
type Store struct {
	pool *pgxpool.Pool
	clk  clock.Clock
}

var _ port.MapDiscoveries = (*Store)(nil)

// New returns a store; clk stamps discovered_at.
func New(pool *pgxpool.Pool, clk clock.Clock) *Store { return &Store{pool: pool, clk: clk} }

// DiscoveredMaps implements port.MapDiscoveries, sorted by map ID.
func (s *Store) DiscoveredMaps(ctx context.Context, c port.CharacterID) ([]port.MapID, error) {
	rows, err := s.pool.Query(ctx, `SELECT map_id FROM map_discoveries WHERE character_id = $1 ORDER BY map_id`, int64(c))
	if err != nil {
		return nil, fmt.Errorf("discoverydb: maps of character %d: %w", c, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("discoverydb: maps of character %d: %w", c, err)
	}
	out := make([]port.MapID, len(ids))
	for i, id := range ids {
		out[i] = port.MapID(id)
	}
	return out, nil
}

// DiscoverMap implements port.MapDiscoveries. An unknown character is
// CHARACTER_NOT_FOUND.
func (s *Store) DiscoverMap(ctx context.Context, c port.CharacterID, m port.MapID) error {
	if m == "" {
		return fmt.Errorf("discoverydb: character %d: empty map", c)
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO map_discoveries (character_id, map_id, discovered_at) VALUES ($1, $2, $3)
		ON CONFLICT (character_id, map_id) DO NOTHING`, int64(c), string(m), s.clk.Now().UTC())
	if err == nil {
		return nil
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == sqlForeignKeyViolation {
		return &port.Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, Detail: fmt.Sprintf("character %d", c)}
	}
	return fmt.Errorf("discoverydb: record map %q for character %d: %w", m, c, err)
}
