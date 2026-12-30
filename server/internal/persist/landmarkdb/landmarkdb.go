// Package landmarkdb is the waystone activation transaction: the
// PostgreSQL implementation of the world's port.WaystoneActivator over
// landmark_discoveries (00021), server/internal/persist/README.md §8.14
// (P2-A15 他方请求).
//
// One ActivateWaystone is one database transaction:
//
//  1. a committed row for (character, request ID) is the result: a resend
//     (every later walk-in, the world's key is the character and the
//     waystone) returns FirstActivation true again and writes nothing; the
//     same request ID naming another waystone is REQUEST_ID_REUSED;
//  2. otherwise insert (character, waystone) with ON CONFLICT DO NOTHING:
//     the insert decides FirstActivation; a waystone already activated by
//     another request writes nothing and is not a first activation.
//
// Concurrent resends of one request serialise on the primary key, so the
// row is written once; the losers read the winner's row again and return
// its result. No domain event is emitted: 06_data/03 has no
// waystone activation event (see README §8.14).
//
// An ordinary landmark's discovery (WaystoneActivation.Plain, P2-S07e)
// is the same transaction writing waystone = false (00048): it counts for
// the exploration objectives but opens no teleport; IsActivated and
// Activated read only waystones.
package landmarkdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// SQLSTATE codes this package maps.
const (
	sqlUniqueViolation     = "23505"
	sqlForeignKeyViolation = "23503"
	requestConstraint      = "landmark_discoveries_request_uq"
)

// Store implements port.WaystoneActivator.
type Store struct {
	pool *pgxpool.Pool
	clk  clock.Clock
}

var _ port.WaystoneActivator = (*Store)(nil)

// New returns a store; clk stamps discovered_at.
func New(pool *pgxpool.Pool, clk clock.Clock) *Store { return &Store{pool: pool, clk: clk} }

// ActivateWaystone implements port.WaystoneActivator.
func (s *Store) ActivateWaystone(ctx context.Context, a port.WaystoneActivation) (port.WaystoneResult, error) {
	if a.RequestID == "" || a.LandmarkID == "" || a.Map == "" {
		return port.WaystoneResult{}, fmt.Errorf("landmarkdb: activation %+v lacks a request, waystone or map", a)
	}
	var res port.WaystoneResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var e error
		res, e = s.activate(ctx, tx, a)
		return e
	})
	if err != nil {
		return port.WaystoneResult{}, wrap(a, err)
	}
	return res, nil
}

// activate runs steps 1–2 in tx.
func (s *Store) activate(ctx context.Context, tx pgx.Tx, a port.WaystoneActivation) (port.WaystoneResult, error) {
	if found, err := previous(ctx, tx, a); err != nil || found {
		return port.WaystoneResult{FirstActivation: found}, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at,
		request_id, root_event_id, waystone) VALUES ($1, $2, $3, $4, $5, $5, $6)
		ON CONFLICT (character_id, landmark_id) DO NOTHING`,
		int64(a.Character), a.LandmarkID, string(a.Map), s.clk.Now().UTC(), a.RequestID, !a.Plain)
	if err != nil {
		return port.WaystoneResult{}, mapInsert(a, err)
	}
	if tag.RowsAffected() == 1 {
		return port.WaystoneResult{FirstActivation: true}, nil
	}
	// The waystone was activated already: by a concurrent resend of this
	// request (committed while the insert waited; READ COMMITTED lets this
	// statement see it) or by another request.
	found, err := previous(ctx, tx, a)
	return port.WaystoneResult{FirstActivation: found}, err
}

// previous reports whether a's request ID was committed for a's waystone;
// a commit for another waystone is REQUEST_ID_REUSED.
func previous(ctx context.Context, tx pgx.Tx, a port.WaystoneActivation) (bool, error) {
	var landmark string
	err := tx.QueryRow(ctx, `SELECT landmark_id FROM landmark_discoveries WHERE character_id = $1 AND request_id = $2`,
		int64(a.Character), a.RequestID).Scan(&landmark)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read request: %w", err)
	}
	if landmark != a.LandmarkID {
		return false, reused(a)
	}
	return true, nil
}

// mapInsert turns the insert's constraint failures into the codes the
// world reports: a concurrent commit of the same request ID for another
// waystone is REQUEST_ID_REUSED, an unknown character CHARACTER_NOT_FOUND.
func mapInsert(a port.WaystoneActivation, err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return fmt.Errorf("record activation: %w", err)
	}
	switch {
	case pg.Code == sqlUniqueViolation && pg.ConstraintName == requestConstraint:
		return reused(a)
	case pg.Code == sqlForeignKeyViolation:
		return &port.Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, Detail: fmt.Sprintf("character %d", a.Character)}
	}
	return fmt.Errorf("record activation: %w", err)
}

func reused(a port.WaystoneActivation) error {
	return &port.Error{Code: pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED,
		Detail: fmt.Sprintf("request %q was committed for another waystone", a.RequestID)}
}

// Querier is what the reads need: a pool or an open transaction (the
// TELEPORT asset command reads inside its own, P2-B12).
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// IsActivated reports whether the character activated the waystone.
func IsActivated(ctx context.Context, q Querier, character int64, landmark string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM landmark_discoveries WHERE character_id = $1 AND landmark_id = $2
		AND waystone)`,
		character, landmark).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("landmarkdb: waystone %q of character %d: %w", landmark, character, err)
	}
	return ok, nil
}

// Activated returns the set of waystones the character activated.
func Activated(ctx context.Context, q Querier, character int64) (map[string]bool, error) {
	rows, err := q.Query(ctx, `SELECT landmark_id FROM landmark_discoveries WHERE character_id = $1 AND waystone`, character)
	if err != nil {
		return nil, fmt.Errorf("landmarkdb: waystones of character %d: %w", character, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("landmarkdb: waystones of character %d: %w", character, err)
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// wrap adds context to infrastructure errors; a *port.Error goes back as
// is.
func wrap(a port.WaystoneActivation, err error) error {
	var pe *port.Error
	if errors.As(err, &pe) {
		return err
	}
	return fmt.Errorf("landmarkdb: activate waystone %q for character %d: %w", a.LandmarkID, a.Character, err)
}

// Execer is what Grant needs: an open transaction.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Grant is a waystone activation written inside another command's
// transaction (the tutorial's one-click skip passes over the step that
// walks the character into the start waystone, P2-D05).
type Grant struct {
	Character         int64
	Landmark, Map     string
	RequestID, RootID string
	At                time.Time
}

// GrantWaystone records g's activation unless the character already has
// the waystone (its row and time stay) or g's request ID was committed.
func GrantWaystone(ctx context.Context, q Execer, g Grant) error {
	if g.RequestID == "" || g.RootID == "" || g.Landmark == "" || g.Map == "" {
		return fmt.Errorf("landmarkdb: grant %+v lacks a request, root, waystone or map", g)
	}
	_, err := q.Exec(ctx, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at,
		request_id, root_event_id, waystone) VALUES ($1, $2, $3, $4, $5, $6, true) ON CONFLICT DO NOTHING`,
		g.Character, g.Landmark, g.Map, g.At.UTC(), g.RequestID, g.RootID)
	if err != nil {
		return fmt.Errorf("landmarkdb: grant waystone %s to character %d: %w", g.Landmark, g.Character, err)
	}
	return nil
}
