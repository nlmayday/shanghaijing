// Package announcedb is the PostgreSQL store of GM announcements
// (announce.Store; table announcements, migration 00052, README §8.18).
package announcedb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
)

// Store implements announce.Store.
type Store struct{ pool *pgxpool.Pool }

var _ announce.Store = (*Store)(nil)

// New wraps a pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const columns = `announcement_id, title, body, priority, starts_at, expires_at, version, withdrawn_at,
	created_by, updated_by, created_at, updated_at`

// ListAnnouncements reads every row, oldest ID first.
func (s *Store) ListAnnouncements(ctx context.Context) ([]announce.Record, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM announcements ORDER BY announcement_id`)
	if err != nil {
		return nil, fmt.Errorf("announcedb: list: %w", err)
	}
	defer rows.Close()
	var out []announce.Record
	for rows.Next() {
		var r announce.Record
		var expires, withdrawn *time.Time
		if err := rows.Scan(&r.ID, &r.Title, &r.Body, &r.Priority, &r.StartsAt, &expires, &r.Version, &withdrawn,
			&r.CreatedBy, &r.UpdatedBy, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, fmt.Errorf("announcedb: scan: %w", err)
		}
		r.StartsAt, r.CreatedAt, r.UpdatedAt = r.StartsAt.UTC(), r.CreatedAt.UTC(), r.UpdatedAt.UTC()
		r.ExpiresAt, r.WithdrawnAt = utcOrZero(expires), utcOrZero(withdrawn)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("announcedb: list: %w", err)
	}
	return out, nil
}

// InsertAnnouncement writes a new row.
func (s *Store) InsertAnnouncement(ctx context.Context, r announce.Record) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO announcements (`+columns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		r.ID, r.Title, r.Body, r.Priority, r.StartsAt, nullable(r.ExpiresAt), r.Version, nullable(r.WithdrawnAt),
		r.CreatedBy, r.UpdatedBy, r.CreatedAt, r.UpdatedAt)
	if err != nil {
		return fmt.Errorf("announcedb: insert %d: %w", r.ID, err)
	}
	return nil
}

// UpdateAnnouncement replaces the editable columns when the stored version
// is prev; otherwise announce.ErrVersionConflict.
func (s *Store) UpdateAnnouncement(ctx context.Context, r announce.Record, prev int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE announcements SET title = $2, body = $3, priority = $4, starts_at = $5,
		expires_at = $6, version = $7, withdrawn_at = $8, updated_by = $9, updated_at = $10
		WHERE announcement_id = $1 AND version = $11`,
		r.ID, r.Title, r.Body, r.Priority, r.StartsAt, nullable(r.ExpiresAt), r.Version, nullable(r.WithdrawnAt),
		r.UpdatedBy, r.UpdatedAt, prev)
	if err != nil {
		return fmt.Errorf("announcedb: update %d: %w", r.ID, err)
	}
	if tag.RowsAffected() != 1 {
		return errors.Join(announce.ErrVersionConflict, fmt.Errorf("announcedb: %d is not at version %d", r.ID, prev))
	}
	return nil
}

func nullable(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func utcOrZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.UTC()
}
