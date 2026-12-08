package accountdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

// TestCharacterRow is one character of a test account, as the GM test
// character rename reads it (总指挥 2026-12-08).
type TestCharacterRow struct {
	AccountID   int64
	AccountName string // the account's password login identifier, "" if none
	CharacterID int64
	DisplayName string
	IsTest      bool
}

// ErrRenameStale: the character is not on a test account or no longer
// carries the expected name.
var ErrRenameStale = errors.New("accountdb: character is not a test character with the expected name")

// TestCharacters lists the characters of accounts with is_test = true,
// ordered by character ID. Formal accounts are excluded by the query; the
// caller checks IsTest again.
func (s *Store) TestCharacters(ctx context.Context) ([]TestCharacterRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.account_id, coalesce((SELECT min(cr.identifier) FROM account_credentials cr
			WHERE cr.account_id = a.account_id AND cr.method = 'PASSWORD' AND cr.revoked_at IS NULL), ''),
		c.character_id, c.display_name, a.is_test
		FROM characters c JOIN accounts a ON a.account_id = c.account_id
		WHERE a.is_test = true ORDER BY c.character_id`)
	if err != nil {
		return nil, fmt.Errorf("accountdb: test characters: %w", err)
	}
	defer rows.Close()
	var out []TestCharacterRow
	for rows.Next() {
		var r TestCharacterRow
		if err := rows.Scan(&r.AccountID, &r.AccountName, &r.CharacterID, &r.DisplayName, &r.IsTest); err != nil {
			return nil, fmt.Errorf("accountdb: test characters: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("accountdb: test characters: %w", err)
	}
	return out, nil
}

// RenameTestCharacter renames a test account's character in one
// transaction: update characters.display_name (only while the account is a
// test account and the name is still oldName, else ErrRenameStale),
// release the current name row at once (delete it, so the old name is free
// again), claim newKey in character_names (taken: account.ErrNameTaken,
// the whole transaction rolls back).
func (s *Store) RenameTestCharacter(ctx context.Context, characterID int64, oldName, newName, newKey string, at time.Time) error {
	return inTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE characters c SET display_name = $3, updated_at = $4
			FROM accounts a WHERE a.account_id = c.account_id AND a.is_test = true
			AND c.character_id = $1 AND c.display_name = $2`, characterID, oldName, newName, at)
		if err != nil {
			return fmt.Errorf("accountdb: rename %d: %w", characterID, err)
		}
		if tag.RowsAffected() != 1 {
			return ErrRenameStale
		}
		if _, err := tx.Exec(ctx, `DELETE FROM character_names WHERE character_id = $1 AND release_at IS NULL`, characterID); err != nil {
			return fmt.Errorf("accountdb: release name of %d: %w", characterID, err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO character_names (name_norm, character_id, display_name, held_since)
			VALUES ($1, $2, $3, $4)`, newKey, characterID, newName, at)
		if uniqueConstraint(err) == conCharacterNamesPkey {
			return account.ErrNameTaken
		}
		if err != nil {
			return fmt.Errorf("accountdb: claim name of %d: %w", characterID, err)
		}
		return nil
	})
}
