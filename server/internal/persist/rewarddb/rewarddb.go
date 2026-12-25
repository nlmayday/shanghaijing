// Package rewarddb is the SQL of reward entitlements and the reward stash
// (P2-B14): reward_entitlements and pending_claims (00043). The rules —
// what a bundle grants, where it lands, when a queued entry moves up —
// live in domain/reward; this package only reads and writes inside a
// transaction its caller owns (or on a pool for the plain reads).
package rewarddb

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

// Entitlement states (05_technology/02 §9; README §8.10.14).
const (
	StateCreated        = "CREATED"
	StateConsumed       = "CONSUMED"
	StateAwaitingSystem = "AWAITING_SYSTEM"
)

// Pending claim states (§9 DELIVERING is the server's delivery queue).
const (
	ClaimDelivering = "DELIVERING"
	ClaimAvailable  = "AVAILABLE"
	ClaimClaimed    = "CLAIMED"
)

// ErrStale: the row was not in the expected state.
var ErrStale = errors.New("rewarddb: row state changed")

// Entitlement is one reward_entitlements row.
type Entitlement struct {
	ID                int64
	Character         int64
	SourceType        string
	SourceID          string
	RewardKey         string
	State             string
	Payload           []byte // JSON object
	Settlement        string // settlement_event_id
	Chapter           string // "" without a material credit
	CreditMilli       int64
	Granted           int64
	ConsumedRequestID string
	Version           int64
}

const selectEntitlement = `SELECT entitlement_id, character_id, source_type, source_id, reward_key, state, payload,
	settlement_event_id, coalesce(material_chapter, ''), material_credit_milli, material_granted,
	coalesce(consumed_request_id, ''), version FROM reward_entitlements`

func scanEntitlement(r pgx.Row) (Entitlement, error) {
	var e Entitlement
	err := r.Scan(&e.ID, &e.Character, &e.SourceType, &e.SourceID, &e.RewardKey, &e.State, &e.Payload, &e.Settlement,
		&e.Chapter, &e.CreditMilli, &e.Granted, &e.ConsumedRequestID, &e.Version)
	return e, err
}

// EnsureEntitlement creates the entitlement of (character, source type,
// source ID, reward key) unless it exists, and returns the stored row
// locked for the transaction: one entitlement per reward, whoever comes
// first (reward_entitlements_source_uq).
func EnsureEntitlement(ctx context.Context, q Querier, e Entitlement, now time.Time) (Entitlement, error) {
	var chapter any
	if e.Chapter != "" {
		chapter = e.Chapter
	}
	payload := e.Payload
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	if _, err := q.Exec(ctx, `INSERT INTO reward_entitlements (entitlement_id, character_id, source_type, source_id,
		reward_key, state, payload, settlement_event_id, material_chapter, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		ON CONFLICT ON CONSTRAINT reward_entitlements_source_uq DO NOTHING`, e.ID, e.Character, e.SourceType,
		e.SourceID, e.RewardKey, e.State, payload, e.Settlement, chapter, now); err != nil {
		return Entitlement{}, fmt.Errorf("rewarddb: entitlement %s/%s/%s of %d: %w", e.SourceType, e.SourceID,
			e.RewardKey, e.Character, err)
	}
	got, err := scanEntitlement(q.QueryRow(ctx, selectEntitlement+` WHERE character_id = $1 AND source_type = $2
		AND source_id = $3 AND reward_key = $4 FOR UPDATE`, e.Character, e.SourceType, e.SourceID, e.RewardKey))
	if err != nil {
		return Entitlement{}, fmt.Errorf("rewarddb: read entitlement %s/%s/%s of %d: %w", e.SourceType, e.SourceID,
			e.RewardKey, e.Character, err)
	}
	return got, nil
}

// EntitlementByID reads one entitlement (the tutorial weapon drop's,
// ISS-331).
func EntitlementByID(ctx context.Context, q Querier, id int64) (Entitlement, error) {
	e, err := scanEntitlement(q.QueryRow(ctx, selectEntitlement+` WHERE entitlement_id = $1`, id))
	if err != nil {
		return Entitlement{}, fmt.Errorf("rewarddb: entitlement %d: %w", id, err)
	}
	return e, nil
}

// Entitlements lists the character's entitlements of one source, by ID.
func Entitlements(ctx context.Context, q Querier, character int64, sourceType, sourceID string) ([]Entitlement, error) {
	rows, err := q.Query(ctx, selectEntitlement+` WHERE character_id = $1 AND source_type = $2 AND source_id = $3
		ORDER BY entitlement_id`, character, sourceType, sourceID)
	if err != nil {
		return nil, fmt.Errorf("rewarddb: entitlements of %d %s/%s: %w", character, sourceType, sourceID, err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entitlement, error) { return scanEntitlement(r) })
	if err != nil {
		return nil, fmt.Errorf("rewarddb: entitlements of %d %s/%s: %w", character, sourceType, sourceID, err)
	}
	return out, nil
}

// Consume moves a CREATED entitlement to CONSUMED with what it delivered
// (the material credit and pieces of its chapter); ErrStale when it is not
// CREATED any more.
func Consume(ctx context.Context, q Querier, id int64, creditMilli, granted int64, requestID string, now time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE reward_entitlements SET state = 'CONSUMED', material_credit_milli = $2,
		material_granted = $3, consumed_request_id = $4, consumed_at = $5, updated_at = $5, version = version + 1
		WHERE entitlement_id = $1 AND state = 'CREATED'`, id, creditMilli, granted, requestID, now)
	if err != nil {
		return fmt.Errorf("rewarddb: consume entitlement %d: %w", id, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("%w: entitlement %d not CREATED", ErrStale, id)
	}
	return nil
}

// ChapterTotals sums the material credit and pieces the character's
// consumed entitlements of a chapter delivered (25 §1 carry).
func ChapterTotals(ctx context.Context, q Querier, character int64, chapter string) (int64, int64, error) {
	var credit, granted int64
	if err := q.QueryRow(ctx, `SELECT coalesce(sum(material_credit_milli), 0), coalesce(sum(material_granted), 0)
		FROM reward_entitlements WHERE character_id = $1 AND material_chapter = $2 AND state = 'CONSUMED'`,
		character, chapter).Scan(&credit, &granted); err != nil {
		return 0, 0, fmt.Errorf("rewarddb: chapter %s of %d: %w", chapter, character, err)
	}
	return credit, granted, nil
}

// ConsumedKeys lists the reward keys of the character's consumed
// entitlements of one source type (P2-B15: the bundles a tutorial already
// delivered), sorted.
func ConsumedKeys(ctx context.Context, q Querier, character int64, sourceType string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT reward_key FROM reward_entitlements WHERE character_id = $1 AND source_type = $2
		AND state = 'CONSUMED' ORDER BY reward_key`, character, sourceType)
	if err != nil {
		return nil, fmt.Errorf("rewarddb: consumed %s keys of %d: %w", sourceType, character, err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("rewarddb: consumed %s keys of %d: %w", sourceType, character, err)
	}
	return keys, nil
}
