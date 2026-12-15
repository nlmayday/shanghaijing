package rewarddb

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Claim is one pending_claims row.
type Claim struct {
	ID            int64
	Character     int64
	Entitlement   int64 // 0 for none
	Seq           int64
	State         string
	SourceNameKey string
	Grants        []byte // JSON array of the entry's grant lines
	CreatedAt     time.Time
	ExpiresAt     time.Time // zero: does not expire (P2)
	Version       int64
}

const selectClaim = `SELECT pending_claim_id, character_id, coalesce(entitlement_id, 0), seq, state, source_name_key,
	grants, created_at, expires_at, version FROM pending_claims`

func scanClaim(r pgx.Row) (Claim, error) {
	var c Claim
	var exp *time.Time
	if err := r.Scan(&c.ID, &c.Character, &c.Entitlement, &c.Seq, &c.State, &c.SourceNameKey, &c.Grants, &c.CreatedAt,
		&exp, &c.Version); err != nil {
		return Claim{}, err
	}
	if exp != nil {
		c.ExpiresAt = *exp
	}
	return c, nil
}

// NextSeq is the character's next entry order.
func NextSeq(ctx context.Context, q Querier, character int64) (int64, error) {
	var n int64
	if err := q.QueryRow(ctx, `SELECT coalesce(max(seq), 0) + 1 FROM pending_claims WHERE character_id = $1`,
		character).Scan(&n); err != nil {
		return 0, fmt.Errorf("rewarddb: next claim order of %d: %w", character, err)
	}
	return n, nil
}

// InsertClaim writes a new entry.
func InsertClaim(ctx context.Context, q Querier, c Claim, now time.Time) error {
	var ent, exp any
	if c.Entitlement != 0 {
		ent = c.Entitlement
	}
	if !c.ExpiresAt.IsZero() {
		exp = c.ExpiresAt
	}
	if _, err := q.Exec(ctx, `INSERT INTO pending_claims (pending_claim_id, character_id, entitlement_id, seq, state,
		source_name_key, grants, expires_at, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		c.ID, c.Character, ent, c.Seq, c.State, c.SourceNameKey, c.Grants, exp, now); err != nil {
		return fmt.Errorf("rewarddb: insert claim %d of %d: %w", c.ID, c.Character, err)
	}
	return nil
}

// OpenClaims lists the character's DELIVERING and AVAILABLE entries in
// order; lock takes their row locks for the transaction.
func OpenClaims(ctx context.Context, q Querier, character int64, lock bool) ([]Claim, error) {
	sql := selectClaim + ` WHERE character_id = $1 AND state IN ('DELIVERING', 'AVAILABLE') ORDER BY seq`
	if lock {
		sql += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, sql, character)
	if err != nil {
		return nil, fmt.Errorf("rewarddb: open claims of %d: %w", character, err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Claim, error) { return scanClaim(r) })
	if err != nil {
		return nil, fmt.Errorf("rewarddb: open claims of %d: %w", character, err)
	}
	return out, nil
}

// MakeAvailable moves a DELIVERING entry up to AVAILABLE.
func MakeAvailable(ctx context.Context, q Querier, id int64, now time.Time) error {
	return setState(ctx, q, id, ClaimDelivering, `state = 'AVAILABLE'`, now)
}

// MarkClaimed closes an AVAILABLE entry as CLAIMED by requestID.
func MarkClaimed(ctx context.Context, q Querier, id int64, requestID string, now time.Time) error {
	return setState(ctx, q, id, ClaimAvailable, `state = 'CLAIMED', claimed_at = $3, claimed_request_id = $4`, now,
		requestID)
}

func setState(ctx context.Context, q Querier, id int64, from, set string, now time.Time, extra ...any) error {
	args := append([]any{id, from, now}, extra...)
	tag, err := q.Exec(ctx, `UPDATE pending_claims SET `+set+`, updated_at = $3, version = version + 1
		WHERE pending_claim_id = $1 AND state = $2`, args...)
	if err != nil {
		return fmt.Errorf("rewarddb: claim %d: %w", id, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("%w: claim %d not %s", ErrStale, id, from)
	}
	return nil
}

// ClaimItems lists the live instances in each entry (items at
// PENDING_CLAIM whose location_ref_id is the entry), by entry, in ID order.
func ClaimItems(ctx context.Context, q Querier, claims []int64) (map[int64][]int64, error) {
	out := map[int64][]int64{}
	if len(claims) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `SELECT location_ref_id, item_id FROM items WHERE location = 'PENDING_CLAIM'
		AND location_ref_id = ANY($1) ORDER BY location_ref_id, item_id`, claims)
	if err != nil {
		return nil, fmt.Errorf("rewarddb: claim items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ref, item int64
		if err := rows.Scan(&ref, &item); err != nil {
			return nil, fmt.Errorf("rewarddb: claim items: %w", err)
		}
		out[ref] = append(out[ref], item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rewarddb: claim items: %w", err)
	}
	return out, nil
}
