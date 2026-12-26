// Package loadoutdb is the SQL of a character's manual, skill bar and
// manual-switch record (P2-A09; 00053, README §8.10.7). The rules live in
// domain/loadout; this package only reads and writes.
package loadoutdb

import (
	"context"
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
}

// Row is a character's stored loadout; Version 0 means no row yet.
type Row struct {
	Manual        string
	Bar           []string // slot order, empty slots as ""
	TrialUsed     bool
	FreeRealm     string    // realm whose free post-breakthrough switch is used; "" none
	CooldownUntil time.Time // zero: never switched
	Version       int64
}

func read(ctx context.Context, q Querier, character int64, lock string) (Row, error) {
	var r Row
	var until *time.Time
	err := q.QueryRow(ctx, `SELECT manual_id, skill_bar, trial_used, free_switch_realm, switch_cooldown_until, version
		FROM character_skill_loadouts WHERE character_id = $1`+lock, character).
		Scan(&r.Manual, &r.Bar, &r.TrialUsed, &r.FreeRealm, &until, &r.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Row{}, nil
	}
	if err != nil {
		return Row{}, fmt.Errorf("loadoutdb: loadout of %d: %w", character, err)
	}
	if until != nil {
		r.CooldownUntil = until.UTC()
	}
	return r, nil
}

// Read reads a character's loadout without a lock.
func Read(ctx context.Context, q Querier, character int64) (Row, error) {
	return read(ctx, q, character, "")
}

// Lock reads a character's loadout with its row locked (the caller holds
// the character's business lock too).
func Lock(ctx context.Context, q Querier, character int64) (Row, error) {
	return read(ctx, q, character, " FOR UPDATE")
}

// Save writes a character's loadout at r.Version, which must be the stored
// version + 1 (1 for a first row).
func Save(ctx context.Context, q Querier, character int64, r Row, now time.Time) error {
	var until *time.Time
	if !r.CooldownUntil.IsZero() {
		until = &r.CooldownUntil
	}
	bar := r.Bar
	if bar == nil {
		bar = []string{}
	}
	if _, err := q.Exec(ctx, `INSERT INTO character_skill_loadouts (character_id, manual_id, skill_bar, trial_used,
		free_switch_realm, switch_cooldown_until, version, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (character_id) DO UPDATE SET manual_id = EXCLUDED.manual_id, skill_bar = EXCLUDED.skill_bar,
		trial_used = EXCLUDED.trial_used, free_switch_realm = EXCLUDED.free_switch_realm,
		switch_cooldown_until = EXCLUDED.switch_cooldown_until, version = EXCLUDED.version,
		updated_at = EXCLUDED.updated_at`,
		character, r.Manual, bar, r.TrialUsed, r.FreeRealm, until, r.Version, now); err != nil {
		return fmt.Errorf("loadoutdb: save loadout of %d: %w", character, err)
	}
	return nil
}

// Node reads a character's realm node (character_progress; no row is
// node 1, the persist README §8.10.5 rule).
func Node(ctx context.Context, q Querier, character int64) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT realm_node FROM character_progress WHERE character_id = $1`, character).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 1, nil
	}
	if err != nil {
		return 0, fmt.Errorf("loadoutdb: node of %d: %w", character, err)
	}
	return n, nil
}

// Class reads a character's class.
func Class(ctx context.Context, q Querier, character int64) (string, error) {
	var class string
	if err := q.QueryRow(ctx, `SELECT class_id FROM characters WHERE character_id = $1`, character).Scan(&class); err != nil {
		return "", fmt.Errorf("loadoutdb: class of %d: %w", character, err)
	}
	return class, nil
}
