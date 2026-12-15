package accountdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

// Character deletion and restore (P2-B16; 00039, README §8.10.17). Every
// write is one transaction; the deletion quota is counted under the
// account row lock so two deletions at once cannot both pass it.

var _ account.Lifecycles = (*Store)(nil)

// Constraint names of 00039.
const (
	conDeletionRequest = "character_deletions_account_id_request_id_key"
	conDeletionPending = "character_deletions_pending_uq"
	conDeletionRestore = "character_deletions_restore_uq"
)

// CredentialByAccount returns the account's non-revoked credential of one
// method.
func (s *Store) CredentialByAccount(ctx context.Context, accountID int64, method string) (account.Credential, error) {
	var c account.Credential
	var secret *string
	err := s.pool.QueryRow(ctx, `SELECT credential_id, account_id, method, identifier, secret_hash, created_at, updated_at
		FROM account_credentials WHERE account_id = $1 AND method = $2 AND revoked_at IS NULL
		ORDER BY credential_id LIMIT 1`, accountID, method).
		Scan(&c.ID, &c.AccountID, &c.Method, &c.Identifier, &secret, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, account.ErrNotFound
	}
	if err != nil {
		return c, fmt.Errorf("accountdb: credential of %d: %w", accountID, err)
	}
	if secret != nil {
		c.SecretHash = *secret
	}
	return c, nil
}

const deletionCols = `deletion_id, account_id, character_id, request_id, requested_at, purge_at, outcome,
	coalesce(restore_request_id, ''), resolved_at`

func scanDeletion(row pgx.Row) (account.Deletion, error) {
	var d account.Deletion
	err := row.Scan(&d.ID, &d.AccountID, &d.CharacterID, &d.RequestID, &d.RequestedAt, &d.PurgeAt, &d.Outcome,
		&d.RestoreRequestID, &d.ResolvedAt)
	return d, err
}

func (s *Store) oneDeletion(ctx context.Context, where string, args ...any) (account.Deletion, error) {
	d, err := scanDeletion(s.pool.QueryRow(ctx, "SELECT "+deletionCols+" FROM character_deletions WHERE "+where, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return d, account.ErrNotFound
	}
	if err != nil {
		return d, fmt.Errorf("accountdb: deletion: %w", err)
	}
	return d, nil
}

// DeletionByRequest implements account.Lifecycles.
func (s *Store) DeletionByRequest(ctx context.Context, accountID int64, requestID string) (account.Deletion, error) {
	return s.oneDeletion(ctx, "account_id = $1 AND request_id = $2", accountID, requestID)
}

// DeletionByRestoreRequest implements account.Lifecycles.
func (s *Store) DeletionByRestoreRequest(ctx context.Context, accountID int64, requestID string) (account.Deletion, error) {
	return s.oneDeletion(ctx, "account_id = $1 AND restore_request_id = $2", accountID, requestID)
}

// DeletionTimesSince implements account.Lifecycles.
func (s *Store) DeletionTimesSince(ctx context.Context, accountID int64, since time.Time) ([]time.Time, error) {
	return deletionTimes(ctx, s.pool, accountID, since)
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func deletionTimes(ctx context.Context, q queryer, accountID int64, since time.Time) ([]time.Time, error) {
	rows, err := q.Query(ctx, `SELECT requested_at FROM character_deletions WHERE account_id = $1 AND requested_at > $2
		ORDER BY requested_at`, accountID, since)
	if err != nil {
		return nil, fmt.Errorf("accountdb: deletion times of %d: %w", accountID, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return nil, fmt.Errorf("accountdb: deletion times of %d: %w", accountID, err)
	}
	return out, nil
}

// MarkDeleted implements account.Lifecycles.
func (s *Store) MarkDeleted(ctx context.Context, d account.Deletion, quota int, since time.Time) error {
	return inTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM accounts WHERE account_id = $1 FOR NO KEY UPDATE`, d.AccountID); err != nil {
			return fmt.Errorf("accountdb: lock account %d: %w", d.AccountID, err)
		}
		times, err := deletionTimes(ctx, tx, d.AccountID, since)
		if err != nil {
			return err
		}
		if len(times) >= quota {
			return account.ErrDeleteQuota
		}
		tag, err := tx.Exec(ctx, `UPDATE characters SET lifecycle = 'PENDING_DELETE', delete_requested_at = $3,
			purge_at = $4, updated_at = $3 WHERE character_id = $1 AND account_id = $2 AND lifecycle = 'ACTIVE'`,
			d.CharacterID, d.AccountID, d.RequestedAt, d.PurgeAt)
		if err != nil {
			return fmt.Errorf("accountdb: mark %d deleted: %w", d.CharacterID, err)
		}
		if tag.RowsAffected() == 0 {
			return account.ErrNotActive
		}
		_, err = tx.Exec(ctx, `INSERT INTO character_deletions (deletion_id, account_id, character_id, request_id,
			requested_at, purge_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			d.ID, d.AccountID, d.CharacterID, d.RequestID, d.RequestedAt, d.PurgeAt)
		switch uniqueConstraint(err) {
		case conDeletionRequest:
			return account.ErrDuplicateRequest
		case conDeletionPending:
			return account.ErrNotActive
		}
		if err != nil {
			return fmt.Errorf("accountdb: insert deletion of %d: %w", d.CharacterID, err)
		}
		return nil
	})
}

// Restore implements account.Lifecycles.
func (s *Store) Restore(ctx context.Context, characterID int64, restoreRequestID string, now time.Time, slotCount int) (account.Deletion, error) {
	var out account.Deletion
	err := inTx(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := scanDeletion(tx.QueryRow(ctx, "SELECT "+deletionCols+` FROM character_deletions
			WHERE character_id = $1 AND outcome = 'PENDING' FOR UPDATE`, characterID))
		if errors.Is(err, pgx.ErrNoRows) {
			return account.ErrNotPending
		}
		if err != nil {
			return fmt.Errorf("accountdb: pending deletion of %d: %w", characterID, err)
		}
		if !now.Before(d.PurgeAt) {
			return account.ErrRecycleOver
		}
		if err := slotFree(ctx, tx, characterID, slotCount); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE characters SET lifecycle = 'ACTIVE', delete_requested_at = NULL, purge_at = NULL,
			updated_at = $2 WHERE character_id = $1`, characterID, now); err != nil {
			return fmt.Errorf("accountdb: restore %d: %w", characterID, err)
		}
		_, err = tx.Exec(ctx, `UPDATE character_deletions SET outcome = 'RESTORED', restore_request_id = $2, resolved_at = $3
			WHERE deletion_id = $1`, d.ID, restoreRequestID, now)
		if uniqueConstraint(err) == conDeletionRestore {
			return account.ErrDuplicateRequest
		}
		if err != nil {
			return fmt.Errorf("accountdb: resolve deletion %d: %w", d.ID, err)
		}
		d.Outcome, d.RestoreRequestID, d.ResolvedAt = account.DeletionRestored, restoreRequestID, &now
		out = d
		return nil
	})
	return out, err
}

// slotFree checks the recycling character's slot is below the slot count
// and held by no other character of the account.
func slotFree(ctx context.Context, tx pgx.Tx, characterID int64, slotCount int) error {
	var slot int16
	var taken bool
	err := tx.QueryRow(ctx, `SELECT c.slot, EXISTS (SELECT 1 FROM characters o WHERE o.account_id = c.account_id
		AND o.slot = c.slot AND o.character_id <> c.character_id AND o.lifecycle IN ('ACTIVE', 'PENDING_DELETE'))
		FROM characters c WHERE c.character_id = $1`, characterID).Scan(&slot, &taken)
	if err != nil {
		return fmt.Errorf("accountdb: slot of %d: %w", characterID, err)
	}
	if taken || int(slot) >= slotCount {
		return account.ErrSlotTaken
	}
	return nil
}

// DueDeletions implements account.Lifecycles.
func (s *Store) DueDeletions(ctx context.Context, now time.Time, limit int) ([]account.Deletion, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+deletionCols+` FROM character_deletions
		WHERE outcome = 'PENDING' AND purge_at <= $1 ORDER BY purge_at, deletion_id LIMIT $2`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("accountdb: due deletions: %w", err)
	}
	defer rows.Close()
	var out []account.Deletion
	for rows.Next() {
		d, err := scanDeletion(rows)
		if err != nil {
			return nil, fmt.Errorf("accountdb: due deletions: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("accountdb: due deletions: %w", err)
	}
	return out, nil
}

// Purge implements account.Lifecycles. The character row, its instances,
// ledgers and history stay; only the lifecycle and the name reservation
// change.
func (s *Store) Purge(ctx context.Context, deletionID int64, now, nameRelease time.Time) (bool, error) {
	purged := false
	err := inTx(ctx, s.pool, func(tx pgx.Tx) error {
		var char int64
		err := tx.QueryRow(ctx, `UPDATE character_deletions SET outcome = 'PURGED', resolved_at = $2
			WHERE deletion_id = $1 AND outcome = 'PENDING' AND purge_at <= $2 RETURNING character_id`, deletionID, now).Scan(&char)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("accountdb: purge deletion %d: %w", deletionID, err)
		}
		if _, err := tx.Exec(ctx, `UPDATE characters SET lifecycle = 'PURGED', updated_at = $2
			WHERE character_id = $1 AND lifecycle = 'PENDING_DELETE'`, char, now); err != nil {
			return fmt.Errorf("accountdb: purge %d: %w", char, err)
		}
		if _, err := tx.Exec(ctx, `UPDATE character_names SET release_at = $2 WHERE character_id = $1 AND release_at IS NULL`,
			char, nameRelease); err != nil {
			return fmt.Errorf("accountdb: reserve names of %d: %w", char, err)
		}
		purged = true
		return nil
	})
	return purged, err
}

// ReleaseNames implements account.Lifecycles.
func (s *Store) ReleaseNames(ctx context.Context, now time.Time, limit int) (int, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM character_names WHERE name_norm IN (SELECT name_norm FROM character_names
		WHERE release_at IS NOT NULL AND release_at <= $1 ORDER BY release_at LIMIT $2)`, now, limit)
	if err != nil {
		return 0, fmt.Errorf("accountdb: release names: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
