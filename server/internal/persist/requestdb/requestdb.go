// Package requestdb is the PostgreSQL implementation of the asset command
// executor's store (asset/tx.Store, asset/tx.Tx): transactions, business
// row locks and the result tables asset_requests (00008, character scope)
// and account_asset_requests (00016, account scope), persist README §8.4
// (P2-B03).
package requestdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
)

// SQLSTATEs the store maps.
const (
	codeUnique        = "23505"
	codeLockTimeout   = "55P03" // lock_not_available
	codeQueryCanceled = "57014" // statement or context cancellation
)

// Store implements tx.Store.
type Store struct{ pool *pgxpool.Pool }

var (
	_ tx.Store        = (*Store)(nil)
	_ tx.Purger       = (*Store)(nil)
	_ tx.SubKeyLookup = (*Store)(nil)
	_ tx.Tx           = (*Tx)(nil)
)

// New wraps a pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// table names the result table and its initiator column of a scope.
func table(s tx.Scope) (string, string, error) {
	switch s {
	case tx.ScopeCharacter:
		return "asset_requests", "character_id", nil
	case tx.ScopeAccount:
		return "account_asset_requests", "account_id", nil
	}
	return "", "", fmt.Errorf("requestdb: scope %q", s)
}

// Begin implements tx.Store.
func (s *Store) Begin(ctx context.Context) (tx.Tx, error) {
	t, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("requestdb: begin: %w", err)
	}
	return &Tx{tx: t}, nil
}

// Lookup implements tx.Store.
func (s *Store) Lookup(ctx context.Context, k tx.Key) (tx.Record, bool, error) {
	tbl, col, err := table(k.Scope)
	if err != nil {
		return tx.Record{}, false, err
	}
	r := tx.Record{Key: k}
	var code, root *string
	err = s.pool.QueryRow(ctx, `SELECT operation, request_hash, status, error_code, result, root_event_id, config_hash,
		accepted_at, committed_at, retain_until FROM `+tbl+` WHERE `+col+` = $1 AND request_id = $2 AND sub_key = $3`,
		k.Actor, k.RequestID, k.SubKey).Scan(&r.Operation, &r.RequestHash, &r.Status, &code, &r.Result, &root,
		&r.ConfigHash, &r.AcceptedAt, &r.CommittedAt, &r.RetainUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Record{}, false, nil
	}
	if err != nil {
		return tx.Record{}, false, fmt.Errorf("requestdb: lookup %s: %w", k.RequestID, err)
	}
	if code != nil {
		r.ErrorCode = *code
	}
	if root != nil {
		r.RootEventID = *root
	}
	return r, true, nil
}

// LookupSubKeys implements tx.SubKeyLookup: every result of the initiator
// and request whose sub key is not empty (pickup: one per drop, ISS-409),
// by sub key. It reads the primary key's prefix (initiator, request_id).
func (s *Store) LookupSubKeys(ctx context.Context, k tx.Key) ([]tx.Record, error) {
	tbl, col, err := table(k.Scope)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT sub_key, operation, request_hash, status, error_code, result, root_event_id,
		config_hash, accepted_at, committed_at, retain_until FROM `+tbl+` WHERE `+col+` = $1 AND request_id = $2
		AND sub_key <> '' ORDER BY sub_key`, k.Actor, k.RequestID)
	if err != nil {
		return nil, fmt.Errorf("requestdb: lookup sub keys %s: %w", k.RequestID, err)
	}
	defer rows.Close()
	var out []tx.Record
	for rows.Next() {
		r := tx.Record{Key: k}
		var code, root *string
		if err := rows.Scan(&r.SubKey, &r.Operation, &r.RequestHash, &r.Status, &code, &r.Result, &root, &r.ConfigHash,
			&r.AcceptedAt, &r.CommittedAt, &r.RetainUntil); err != nil {
			return nil, fmt.Errorf("requestdb: lookup sub keys %s: %w", k.RequestID, err)
		}
		if code != nil {
			r.ErrorCode = *code
		}
		if root != nil {
			r.RootEventID = *root
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("requestdb: lookup sub keys %s: %w", k.RequestID, err)
	}
	return out, nil
}

// PurgeExpired implements tx.Purger: it deletes at most limit rows of the
// scope's result table whose retain_until is before cutoff, using the
// retain_until index (00008, 00016).
func (s *Store) PurgeExpired(ctx context.Context, scope tx.Scope, cutoff time.Time, limit int) (int, error) {
	tbl, _, err := table(scope)
	if err != nil {
		return 0, err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM `+tbl+` WHERE ctid IN (
		SELECT ctid FROM `+tbl+` WHERE retain_until < $1 ORDER BY retain_until LIMIT $2)`, cutoff, limit)
	if err != nil {
		return 0, fmt.Errorf("requestdb: purge %s: %w", tbl, err)
	}
	return int(tag.RowsAffected()), nil
}

// SaveFinal implements tx.Store.
func (s *Store) SaveFinal(ctx context.Context, r tx.Record) error {
	return pgx.BeginFunc(ctx, s.pool, func(t pgx.Tx) error { return insert(ctx, t, r) })
}

func insert(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, r tx.Record) error {
	tbl, col, err := table(r.Scope)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO `+tbl+` (`+col+`, request_id, sub_key, operation, request_hash, status,
		error_code, result, root_event_id, config_hash, accepted_at, committed_at, retain_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		r.Actor, r.RequestID, r.SubKey, r.Operation, r.RequestHash, string(r.Status), nullable(r.ErrorCode), r.Result,
		nullable(r.RootEventID), r.ConfigHash, r.AcceptedAt, r.CommittedAt, r.RetainUntil)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == codeUnique {
		return fmt.Errorf("%w: %s", tx.ErrDuplicate, r.RequestID)
	}
	if err != nil {
		return fmt.Errorf("requestdb: save result %s: %w", r.RequestID, err)
	}
	return nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Tx implements tx.Tx over one pgx transaction.
type Tx struct{ tx pgx.Tx }

// Exec implements tx.Querier.
func (t *Tx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return t.tx.Exec(ctx, sql, args...)
}

// QueryRow implements tx.Querier.
func (t *Tx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return t.tx.QueryRow(ctx, sql, args...)
}

// Query implements tx.Querier.
func (t *Tx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.tx.Query(ctx, sql, args...)
}

// lockSQL is the row lock of each resource type. Instances and wallets
// take FOR UPDATE like persist/itemdb and persist/walletdb; the parents
// that many rows reference (characters, accounts, containers) take FOR NO
// KEY UPDATE, which does not block other transactions' foreign key checks.
// A missing row takes no lock: the handler reports it as not found.
var lockSQL = map[tx.ResourceType]string{
	tx.ResCharacter: `SELECT 1 FROM characters WHERE character_id = $1 FOR NO KEY UPDATE`,
	tx.ResAccount:   `SELECT 1 FROM accounts WHERE account_id = $1 FOR NO KEY UPDATE`,
	tx.ResItem:      `SELECT 1 FROM items WHERE item_id = $1 FOR UPDATE`,
	tx.ResWallet:    `SELECT 1 FROM wallets WHERE wallet_id = $1 FOR UPDATE`,
	tx.ResReceive:   `SELECT 1 FROM containers WHERE container_id = $1 FOR NO KEY UPDATE`,
}

// Lock implements tx.Tx.
func (t *Tx) Lock(ctx context.Context, k tx.LockKey) error {
	q, ok := lockSQL[k.Type]
	if !ok {
		return fmt.Errorf("requestdb: lock type %d", k.Type)
	}
	var one int
	err := t.tx.QueryRow(ctx, q, k.ID).Scan(&one)
	if err == nil || errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	var pe *pgconn.PgError
	if errors.Is(err, context.DeadlineExceeded) || pgconn.Timeout(err) ||
		(errors.As(err, &pe) && (pe.Code == codeLockTimeout || pe.Code == codeQueryCanceled)) {
		return fmt.Errorf("%w: type %d id %d: %w", tx.ErrLockTimeout, k.Type, k.ID, err)
	}
	return fmt.Errorf("requestdb: lock type %d id %d: %w", k.Type, k.ID, err)
}

// SaveResult implements tx.Tx.
func (t *Tx) SaveResult(ctx context.Context, r tx.Record) error { return insert(ctx, t.tx, r) }

// Commit implements tx.Tx.
func (t *Tx) Commit(ctx context.Context) error { return t.tx.Commit(ctx) }

// Rollback implements tx.Tx.
func (t *Tx) Rollback(ctx context.Context) error {
	if err := t.tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return err
	}
	return nil
}
