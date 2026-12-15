// Package settingsdb is the SQL of account settings and the per-character
// hotbar layout (P2-B16; 00039, README §8.10.18). Validation, defaults and
// structure migrations live in domain/settings; this package only reads
// and writes.
package settingsdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is a transaction (or a pool for the plain reads).
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Value is one stored setting: a JSON scalar and the structure version
// it was written under.
type Value struct {
	Key           string
	Raw           json.RawMessage
	SchemaVersion int
}

// Settings is an account's stored settings; Version 0 means never written.
type Settings struct {
	Version       int64
	SchemaVersion int
	Values        []Value
}

func readSettings(ctx context.Context, q Querier, account int64, lock string) (Settings, error) {
	var s Settings
	err := q.QueryRow(ctx, `SELECT version, schema_version FROM account_settings WHERE account_id = $1`+lock, account).
		Scan(&s.Version, &s.SchemaVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("settingsdb: settings of %d: %w", account, err)
	}
	rows, err := q.Query(ctx, `SELECT key, value, schema_version FROM settings WHERE account_id = $1 ORDER BY key`, account)
	if err != nil {
		return Settings{}, fmt.Errorf("settingsdb: settings of %d: %w", account, err)
	}
	s.Values, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Value, error) {
		var v Value
		err := r.Scan(&v.Key, &v.Raw, &v.SchemaVersion)
		return v, err
	})
	if err != nil {
		return Settings{}, fmt.Errorf("settingsdb: settings of %d: %w", account, err)
	}
	return s, nil
}

// ReadSettings reads an account's settings without a lock.
func ReadSettings(ctx context.Context, q Querier, account int64) (Settings, error) {
	return readSettings(ctx, q, account, "")
}

// LockSettings reads an account's settings with its header row locked
// (the caller also holds the account's business lock).
func LockSettings(ctx context.Context, q Querier, account int64) (Settings, error) {
	return readSettings(ctx, q, account, " FOR UPDATE")
}

// SaveSettings replaces the account's stored settings with s (header at
// s.Version, which must be the stored version + 1).
func SaveSettings(ctx context.Context, q Querier, account int64, s Settings, now time.Time) error {
	if _, err := q.Exec(ctx, `INSERT INTO account_settings (account_id, version, schema_version, updated_at)
		VALUES ($1, $2, $3, $4) ON CONFLICT (account_id) DO UPDATE
		SET version = EXCLUDED.version, schema_version = EXCLUDED.schema_version, updated_at = EXCLUDED.updated_at`,
		account, s.Version, s.SchemaVersion, now); err != nil {
		return fmt.Errorf("settingsdb: header of %d: %w", account, err)
	}
	if _, err := q.Exec(ctx, `DELETE FROM settings WHERE account_id = $1`, account); err != nil {
		return fmt.Errorf("settingsdb: clear %d: %w", account, err)
	}
	for _, v := range s.Values {
		if _, err := q.Exec(ctx, `INSERT INTO settings (account_id, key, value, schema_version, updated_at)
			VALUES ($1, $2, $3, $4, $5)`, account, v.Key, []byte(v.Raw), v.SchemaVersion, now); err != nil {
			return fmt.Errorf("settingsdb: %d %s: %w", account, v.Key, err)
		}
	}
	return nil
}

// Slot is one stored hotbar slot.
type Slot struct {
	Bar            int    `json:"bar"`
	Slot           int    `json:"slot"`
	SkillID        string `json:"skill_id,omitempty"`
	ItemTemplateID string `json:"item_template_id,omitempty"`
}

// Hotbar is a character's stored layout; Version 0 means never written.
type Hotbar struct {
	Version       int64
	SchemaVersion int
	Raw           json.RawMessage // the slots array as stored
}

func readHotbar(ctx context.Context, q Querier, character int64, lock string) (Hotbar, error) {
	var h Hotbar
	err := q.QueryRow(ctx, `SELECT version, schema_version, slots FROM character_hotbars WHERE character_id = $1`+lock,
		character).Scan(&h.Version, &h.SchemaVersion, &h.Raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return Hotbar{}, nil
	}
	if err != nil {
		return Hotbar{}, fmt.Errorf("settingsdb: hotbar of %d: %w", character, err)
	}
	return h, nil
}

// ReadHotbar reads a character's layout without a lock.
func ReadHotbar(ctx context.Context, q Querier, character int64) (Hotbar, error) {
	return readHotbar(ctx, q, character, "")
}

// LockHotbar reads a character's layout with its row locked.
func LockHotbar(ctx context.Context, q Querier, character int64) (Hotbar, error) {
	return readHotbar(ctx, q, character, " FOR UPDATE")
}

// SaveHotbar writes a character's layout at h.Version.
func SaveHotbar(ctx context.Context, q Querier, character int64, h Hotbar, now time.Time) error {
	if _, err := q.Exec(ctx, `INSERT INTO character_hotbars (character_id, version, schema_version, slots, updated_at)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (character_id) DO UPDATE
		SET version = EXCLUDED.version, schema_version = EXCLUDED.schema_version, slots = EXCLUDED.slots,
		updated_at = EXCLUDED.updated_at`, character, h.Version, h.SchemaVersion, []byte(h.Raw), now); err != nil {
		return fmt.Errorf("settingsdb: hotbar of %d: %w", character, err)
	}
	return nil
}

// ClassOf reads a character's class.
func ClassOf(ctx context.Context, q Querier, character int64) (string, error) {
	var class string
	if err := q.QueryRow(ctx, `SELECT class_id FROM characters WHERE character_id = $1`, character).Scan(&class); err != nil {
		return "", fmt.Errorf("settingsdb: class of %d: %w", character, err)
	}
	return class, nil
}
