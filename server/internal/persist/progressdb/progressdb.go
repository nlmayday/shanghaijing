// Package progressdb is the SQL of character growth (P2-B09): the
// character_progress row (00029), the cultivation entries (00030) and the
// breakthrough capacity bonus on containers. The rules live in rules/realm
// and the flow in domain/realm; this package only reads and writes.
package progressdb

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
}

// Row is one character_progress row. A character without one is at node 1
// with 0 cultivation and version 0 (00029).
type Row struct {
	Node         int
	Cultivation  int64
	Version      int64
	BonusApplied []int // breakthrough nodes whose capacity bonus was added
}

// Initial is the progress of a character without a row.
var Initial = Row{Node: 1}

const selectRow = `SELECT realm_node, cultivation, version, breakthrough_bonus_applied FROM character_progress
	WHERE character_id = $1`

func scan(r pgx.Row) (Row, error) {
	var out Row
	var bonus []int16
	if err := r.Scan(&out.Node, &out.Cultivation, &out.Version, &bonus); err != nil {
		return Row{}, err
	}
	for _, b := range bonus {
		out.BonusApplied = append(out.BonusApplied, int(b))
	}
	return out, nil
}

// Read reads the row without a lock; found is false without one.
func Read(ctx context.Context, q Querier, character int64) (Row, bool, error) {
	r, err := scan(q.QueryRow(ctx, selectRow, character))
	if errors.Is(err, pgx.ErrNoRows) {
		return Initial, false, nil
	}
	if err != nil {
		return Row{}, false, fmt.Errorf("progressdb: read %d: %w", character, err)
	}
	return r, true, nil
}

// Lock creates the row when missing (node 1, 0) and locks it for the
// transaction. Callers locking several characters do it in ascending ID
// order.
func Lock(ctx context.Context, q Querier, character int64, now time.Time) (Row, error) {
	if _, err := q.Exec(ctx, `INSERT INTO character_progress (character_id, updated_at) VALUES ($1, $2)
		ON CONFLICT (character_id) DO NOTHING`, character, now); err != nil {
		return Row{}, fmt.Errorf("progressdb: create %d: %w", character, err)
	}
	r, err := scan(q.QueryRow(ctx, selectRow+` FOR UPDATE`, character))
	if err != nil {
		return Row{}, fmt.Errorf("progressdb: lock %d: %w", character, err)
	}
	return r, nil
}

// Save writes the node and cultivation of a locked row and returns the new
// version (every save raises it by one).
func Save(ctx context.Context, q Querier, character int64, node int, cultivation int64, now time.Time) (int64, error) {
	var v int64
	err := q.QueryRow(ctx, `UPDATE character_progress SET realm_node = $2, cultivation = $3, version = version + 1,
		updated_at = $4 WHERE character_id = $1 RETURNING version`, character, node, cultivation, now).Scan(&v)
	if err != nil {
		return 0, fmt.Errorf("progressdb: save %d: %w", character, err)
	}
	return v, nil
}

// Reached is one element of node_reached.
type Reached struct {
	Node      int      `json:"node"`
	AtUnixMs  int64    `json:"at_unix_ms"`
	Cause     string   `json:"cause"`
	RequestID string   `json:"request_id"`
	UnlockIDs []string `json:"unlock_ids"`
}

// AppendReached records the first arrival at a node; false when the node
// was already reached (same node only once).
func AppendReached(ctx context.Context, q Querier, character int64, r Reached) (bool, error) {
	if r.UnlockIDs == nil {
		r.UnlockIDs = []string{}
	}
	elem, err := json.Marshal([]Reached{r})
	if err != nil {
		return false, fmt.Errorf("progressdb: reached %d: %w", r.Node, err)
	}
	probe, err := json.Marshal([]map[string]int{{"node": r.Node}})
	if err != nil {
		return false, fmt.Errorf("progressdb: reached %d: %w", r.Node, err)
	}
	tag, err := q.Exec(ctx, `UPDATE character_progress SET node_reached = node_reached || $2::jsonb
		WHERE character_id = $1 AND NOT node_reached @> $3::jsonb`, character, string(elem), string(probe))
	if err != nil {
		return false, fmt.Errorf("progressdb: reached %d of %d: %w", r.Node, character, err)
	}
	return tag.RowsAffected() == 1, nil
}

// ReachedNodes lists the nodes in node_reached, in arrival order.
func ReachedNodes(ctx context.Context, q Querier, character int64) ([]int, error) {
	var raw []byte
	err := q.QueryRow(ctx, `SELECT node_reached FROM character_progress WHERE character_id = $1`, character).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("progressdb: reached of %d: %w", character, err)
	}
	var rs []Reached
	if err := json.Unmarshal(raw, &rs); err != nil {
		return nil, fmt.Errorf("progressdb: reached of %d: %w", character, err)
	}
	out := make([]int, len(rs))
	for i, r := range rs {
		out[i] = r.Node
	}
	return out, nil
}

// MarkBonus records that node's breakthrough capacity bonus was added;
// false when it already was (BASE-B12: once).
func MarkBonus(ctx context.Context, q Querier, character int64, node int) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE character_progress SET breakthrough_bonus_applied = array_append(breakthrough_bonus_applied, $2::smallint)
		WHERE character_id = $1 AND NOT ($2::smallint = ANY (breakthrough_bonus_applied))`, character, node)
	if err != nil {
		return false, fmt.Errorf("progressdb: bonus %d of %d: %w", node, character, err)
	}
	return tag.RowsAffected() == 1, nil
}

// GrowContainer adds slots to the character's container of a kind and
// raises its version; false when the character has no such container.
func GrowContainer(ctx context.Context, q Querier, character int64, kind string, slots int, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE containers SET capacity = capacity + $3, version = version + 1, updated_at = $4
		WHERE owner_character_id = $1 AND kind = $2`, character, kind, slots, now)
	if err != nil {
		return false, fmt.Errorf("progressdb: grow %s of %d: %w", kind, character, err)
	}
	return tag.RowsAffected() > 0, nil
}

// AccountOf is the account of a character.
func AccountOf(ctx context.Context, q Querier, character int64) (int64, error) {
	var acct int64
	if err := q.QueryRow(ctx, `SELECT account_id FROM characters WHERE character_id = $1`, character).Scan(&acct); err != nil {
		return 0, fmt.Errorf("progressdb: account of %d: %w", character, err)
	}
	return acct, nil
}

// Entry is one cultivation_entries row. Amount is what reached the
// character; OfferedAmount what a grant offered before a boundary or the
// last node cut it (a spend's is its own amount; 00042, P2-B09c).
type Entry struct {
	EntryID       int64
	CharacterID   int64
	Amount        int64
	OfferedAmount int64
	BaseAmount    int64
	Multipliers   []byte // JSON object of the multiplier zones
	BudgetAccount string // "" is NULL
	Before, After int64
	NodeBefore    int
	NodeAfter     int
	BusinessType  string
	BusinessID    string
	Leg           string
	SourceClass   string
	RequestID     string
	RootEventID   string
	ConfigHash    string
	CreatedAt     time.Time
}

// Ledger is the sum of a character's cultivation entries and whether any
// of them is legacy (written before 00042; P2-B09c b)).
type Ledger struct {
	Sum    int64
	Legacy bool
}

// LedgerOf sums character's cultivation entries.
func LedgerOf(ctx context.Context, q Querier, character int64) (Ledger, error) {
	var l Ledger
	if err := q.QueryRow(ctx, `SELECT coalesce(sum(amount), 0), coalesce(bool_or(legacy), false)
		FROM cultivation_entries WHERE character_id = $1`, character).Scan(&l.Sum, &l.Legacy); err != nil {
		return Ledger{}, fmt.Errorf("progressdb: ledger of %d: %w", character, err)
	}
	return l, nil
}

// InsertEntry writes a cultivation entry (append only; one per business,
// business ID and leg).
func InsertEntry(ctx context.Context, q Querier, e Entry) error {
	var budget *string
	if e.BudgetAccount != "" {
		budget = &e.BudgetAccount
	}
	_, err := q.Exec(ctx, `INSERT INTO cultivation_entries (entry_id, character_id, amount, base_amount, multipliers,
		budget_account, before, after, node_before, node_after, business_type, business_id, leg, source_class, request_id,
		root_event_id, config_hash, created_at, offered_amount)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
		e.EntryID, e.CharacterID, e.Amount, e.BaseAmount, e.Multipliers, budget, e.Before, e.After, e.NodeBefore,
		e.NodeAfter, e.BusinessType, e.BusinessID, e.Leg, e.SourceClass, e.RequestID, e.RootEventID, e.ConfigHash, e.CreatedAt,
		e.OfferedAmount)
	if err != nil {
		return fmt.Errorf("progressdb: cultivation entry %s/%s/%s: %w", e.BusinessType, e.BusinessID, e.Leg, err)
	}
	return nil
}
