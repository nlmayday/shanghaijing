// Package tutorialdb is the SQL of tutorial progress (P2-B15):
// tutorial_progress (00046). The state machine lives in domain/tutorial;
// this package only reads and writes, inside a transaction its caller
// owns (or on a pool for the plain reads).
package tutorialdb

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
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// States of a row.
const (
	StateActive    = "ACTIVE"
	StateCompleted = "COMPLETED"
	StateSkipped   = "SKIPPED"
)

// ErrStale: the row's version is not the one the update expected.
var ErrStale = errors.New("tutorialdb: progress changed")

// Row is one tutorial_progress row. Zero times are NULL; an empty
// GrantRequestID or LastRequestID is NULL.
type Row struct {
	Character      int64
	Tutorial       string
	Account        int64
	State          string
	Step           int
	Attempt        int
	Replay         bool
	StepStartedAt  time.Time
	StartedAt      time.Time
	CompletedAt    time.Time
	SkippedAt      time.Time
	FinishedAt     time.Time
	GrantRequestID string
	LastRequestID  string
	LastKind       string
	Version        int64
}

const columns = `character_id, tutorial_id, account_id, state, step, attempt, replay, step_started_at, started_at,
	completed_at, skipped_at, finished_at, grant_request_id, last_request_id, last_kind, version`

func scan(r pgx.Row) (Row, error) {
	var x Row
	var completed, skipped, finished *time.Time
	var grant, last, kind *string
	err := r.Scan(&x.Character, &x.Tutorial, &x.Account, &x.State, &x.Step, &x.Attempt, &x.Replay, &x.StepStartedAt,
		&x.StartedAt, &completed, &skipped, &finished, &grant, &last, &kind, &x.Version)
	x.CompletedAt, x.SkippedAt, x.FinishedAt = deref(completed), deref(skipped), deref(finished)
	x.GrantRequestID, x.LastRequestID, x.LastKind = derefStr(grant), derefStr(last), derefStr(kind)
	return x, err
}

func deref(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Get reads one row; ok is false when the character never started the
// tutorial. lock takes the row lock (inside a transaction).
func Get(ctx context.Context, q Querier, character int64, tutorial string, lock bool) (Row, bool, error) {
	sql := `SELECT ` + columns + ` FROM tutorial_progress WHERE character_id = $1 AND tutorial_id = $2`
	if lock {
		sql += ` FOR UPDATE`
	}
	r, err := scan(q.QueryRow(ctx, sql, character, tutorial))
	if errors.Is(err, pgx.ErrNoRows) {
		return Row{}, false, nil
	}
	if err != nil {
		return Row{}, false, fmt.Errorf("tutorialdb: get %d %s: %w", character, tutorial, err)
	}
	return r, true, nil
}

// List reads every row of a character, by tutorial ID.
func List(ctx context.Context, q Querier, character int64) ([]Row, error) {
	rows, err := q.Query(ctx, `SELECT `+columns+` FROM tutorial_progress WHERE character_id = $1 ORDER BY tutorial_id`,
		character)
	if err != nil {
		return nil, fmt.Errorf("tutorialdb: list %d: %w", character, err)
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("tutorialdb: list %d: %w", character, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Insert writes a new row (version 1); inserted is false when the row
// already exists (a concurrent start), which is not an error.
func Insert(ctx context.Context, q Querier, r Row, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `INSERT INTO tutorial_progress (character_id, tutorial_id, account_id, state, step, attempt,
		replay, step_started_at, started_at, completed_at, skipped_at, finished_at, grant_request_id, last_request_id,
		last_kind, version, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, 1, $16)
		ON CONFLICT (character_id, tutorial_id) DO NOTHING`,
		r.Character, r.Tutorial, r.Account, r.State, r.Step, r.Attempt, r.Replay, r.StepStartedAt, r.StartedAt,
		nullTime(r.CompletedAt), nullTime(r.SkippedAt), nullTime(r.FinishedAt), nullStr(r.GrantRequestID),
		nullStr(r.LastRequestID), nullStr(r.LastKind), now)
	if err != nil {
		return false, fmt.Errorf("tutorialdb: insert %d %s: %w", r.Character, r.Tutorial, err)
	}
	return tag.RowsAffected() == 1, nil
}

// Update writes r's mutable columns when the stored version is
// r.Version, raising it by one; ErrStale otherwise.
func Update(ctx context.Context, q Querier, r Row, now time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE tutorial_progress SET state = $3, step = $4, attempt = $5, replay = $6,
		step_started_at = $7, completed_at = $8, skipped_at = $9, finished_at = $10, grant_request_id = $11,
		last_request_id = $12, last_kind = $13, version = version + 1, updated_at = $14
		WHERE character_id = $1 AND tutorial_id = $2 AND version = $15`,
		r.Character, r.Tutorial, r.State, r.Step, r.Attempt, r.Replay, r.StepStartedAt, nullTime(r.CompletedAt),
		nullTime(r.SkippedAt), nullTime(r.FinishedAt), nullStr(r.GrantRequestID), nullStr(r.LastRequestID),
		nullStr(r.LastKind), now, r.Version)
	if err != nil {
		return fmt.Errorf("tutorialdb: update %d %s: %w", r.Character, r.Tutorial, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("%w: %d %s at version %d", ErrStale, r.Character, r.Tutorial, r.Version)
	}
	return nil
}

// AccountCompleted reports whether any character of the account other
// than except completed the tutorial at least once (CORE-009: 账号已有
// 角色完成过教学).
func AccountCompleted(ctx context.Context, q Querier, account, except int64, tutorial string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tutorial_progress WHERE account_id = $1 AND tutorial_id = $2
		AND completed_at IS NOT NULL AND character_id <> $3)`, account, tutorial, except).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("tutorialdb: account %d completed %s: %w", account, tutorial, err)
	}
	return ok, nil
}
