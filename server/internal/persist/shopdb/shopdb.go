// Package shopdb is the SQL of the NPC shop (P2-B10): orders (shop_orders,
// 00032) and purchase and stock counters (shop_purchase_counters, 00033),
// server/internal/persist/README.md §8.10.8–§8.10.9. Every function runs on
// a querier the caller gives: inside an asset command's transaction
// (domain/shop handlers) or on the pool for the read-only shop view. It
// never begins or commits.
package shopdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is a transaction or the pool.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Counter scopes (shop_purchase_counters.scope).
const (
	ScopeCharacter = "CHARACTER"
	ScopeAccount   = "ACCOUNT"
	ScopeStock     = "STOCK" // server-wide stock, owner 0
)

// Key names one counter row.
type Key struct {
	Scope       string
	Owner       int64
	Offer       string
	PeriodStart time.Time
}

// LockCounter returns the counter's purchased amount under a row lock,
// creating the row at 0 when missing; reset is the next reset instant, nil
// for a counter that never resets.
func LockCounter(ctx context.Context, q Querier, k Key, reset *time.Time, now time.Time) (int64, error) {
	if _, err := q.Exec(ctx, `INSERT INTO shop_purchase_counters (scope, owner_id, offer_id, period_start, purchased,
		reset_at, updated_at) VALUES ($1, $2, $3, $4, 0, $5, $6) ON CONFLICT DO NOTHING`,
		k.Scope, k.Owner, k.Offer, k.PeriodStart, reset, now); err != nil {
		return 0, fmt.Errorf("shopdb: counter %+v: %w", k, err)
	}
	var n int64
	err := q.QueryRow(ctx, `SELECT purchased FROM shop_purchase_counters WHERE scope = $1 AND owner_id = $2
		AND offer_id = $3 AND period_start = $4 FOR UPDATE`, k.Scope, k.Owner, k.Offer, k.PeriodStart).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("shopdb: lock counter %+v: %w", k, err)
	}
	return n, nil
}

// LockExisting returns an existing counter's purchased amount under a row
// lock; false when the row does not exist (nothing is created).
func LockExisting(ctx context.Context, q Querier, k Key) (int64, bool, error) {
	var n int64
	err := q.QueryRow(ctx, `SELECT purchased FROM shop_purchase_counters WHERE scope = $1 AND owner_id = $2
		AND offer_id = $3 AND period_start = $4 FOR UPDATE`, k.Scope, k.Owner, k.Offer, k.PeriodStart).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("shopdb: lock counter %+v: %w", k, err)
	}
	return n, true, nil
}

// AddCounter adds delta (negative on an undo) to a counter the caller
// holds locked; the table refuses a negative count.
func AddCounter(ctx context.Context, q Querier, k Key, delta int64, now time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE shop_purchase_counters SET purchased = purchased + $5, version = version + 1,
		updated_at = $6 WHERE scope = $1 AND owner_id = $2 AND offer_id = $3 AND period_start = $4`,
		k.Scope, k.Owner, k.Offer, k.PeriodStart, delta, now)
	if err != nil {
		return fmt.Errorf("shopdb: add %d to counter %+v: %w", delta, k, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("shopdb: counter %+v missing", k)
	}
	return nil
}

// ReadCounter is a counter's purchased amount without a lock; 0 when the
// row does not exist.
func ReadCounter(ctx context.Context, q Querier, k Key) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `SELECT purchased FROM shop_purchase_counters WHERE scope = $1 AND owner_id = $2
		AND offer_id = $3 AND period_start = $4`, k.Scope, k.Owner, k.Offer, k.PeriodStart).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("shopdb: read counter %+v: %w", k, err)
	}
	return n, nil
}

// Order states (shop_orders.state).
const (
	StateCompleted = "COMPLETED"
	StateUndone    = "UNDONE"
)

// Order is one shop_orders row.
type Order struct {
	ID            int64
	Character     int64
	RequestID     string
	ShopID        string
	OfferID       string
	OfferVersion  int64
	UnitPrice     int64
	Quantity      int64
	TotalPrice    int64
	Currency      string
	State         string
	UndoUntil     time.Time
	ItemIDs       []int64
	ItemAmounts   []int64
	Merged        bool
	WalletEntryID int64 // 0: no entry (a free order)
	PeriodStart   time.Time
	CommittedAt   time.Time
}

const orderColumns = `order_id, character_id, request_id, shop_id, offer_id, offer_version, unit_price, quantity,
	total_price, currency_id, state, undo_until, item_ids, item_amounts, merged, coalesce(wallet_entry_id, 0),
	period_start, committed_at`

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.Character, &o.RequestID, &o.ShopID, &o.OfferID, &o.OfferVersion, &o.UnitPrice,
		&o.Quantity, &o.TotalPrice, &o.Currency, &o.State, &o.UndoUntil, &o.ItemIDs, &o.ItemAmounts, &o.Merged,
		&o.WalletEntryID, &o.PeriodStart, &o.CommittedAt)
	return o, err
}

// InsertOrder writes a completed order.
func InsertOrder(ctx context.Context, q Querier, o Order) error {
	var entry any
	if o.WalletEntryID != 0 {
		entry = o.WalletEntryID
	}
	_, err := q.Exec(ctx, `INSERT INTO shop_orders (order_id, character_id, request_id, shop_id, offer_id, offer_version,
		unit_price, quantity, total_price, currency_id, state, undo_until, item_ids, item_amounts, merged, wallet_entry_id,
		period_start, committed_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'COMPLETED', $11, $12, $13, $14, $15,
		$16, $17)`, o.ID, o.Character, o.RequestID, o.ShopID, o.OfferID, o.OfferVersion, o.UnitPrice, o.Quantity,
		o.TotalPrice, o.Currency, o.UndoUntil, o.ItemIDs, o.ItemAmounts, o.Merged, entry, o.PeriodStart, o.CommittedAt)
	if err != nil {
		return fmt.Errorf("shopdb: order %d (%s): %w", o.ID, o.RequestID, err)
	}
	return nil
}

// LockOrder reads the character's order of a purchase request under a row
// lock; false when there is none.
func LockOrder(ctx context.Context, q Querier, character int64, requestID string) (Order, bool, error) {
	o, err := scanOrder(q.QueryRow(ctx, `SELECT `+orderColumns+` FROM shop_orders WHERE character_id = $1
		AND request_id = $2 FOR UPDATE`, character, requestID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, false, nil
	}
	if err != nil {
		return Order{}, false, fmt.Errorf("shopdb: order %q of %d: %w", requestID, character, err)
	}
	return o, true, nil
}

// MarkUndone records the undo of an order (COMPLETED → UNDONE).
func MarkUndone(ctx context.Context, q Querier, orderID int64, undoRequestID string, now time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE shop_orders SET state = 'UNDONE', undo_request_id = $2, undone_at = $3
		WHERE order_id = $1 AND state = 'COMPLETED'`, orderID, undoRequestID, now)
	if err != nil {
		return fmt.Errorf("shopdb: undo order %d: %w", orderID, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("shopdb: order %d is not completed", orderID)
	}
	return nil
}

// RecentOrders lists the character's completed orders in a shop whose undo
// window is still open at now, newest first.
func RecentOrders(ctx context.Context, q Querier, character int64, shopID string, now time.Time) ([]Order, error) {
	rows, err := q.Query(ctx, `SELECT `+orderColumns+` FROM shop_orders WHERE character_id = $1 AND shop_id = $2
		AND state = 'COMPLETED' AND undo_until > $3 ORDER BY committed_at DESC, order_id DESC`, character, shopID, now)
	if err != nil {
		return nil, fmt.Errorf("shopdb: recent orders of %d: %w", character, err)
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("shopdb: recent orders of %d: %w", character, err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Untouched reports whether an instance's ledger shows nothing since its
// creation but locks, unlocks and moves inside the bag with the same
// amount: no use, split, merge or transfer (24 §8.1). A TEST_MARKED row
// (the ISS-407 backfill) only marks it and does not count.
func Untouched(ctx context.Context, q Querier, itemID int64) (bool, error) {
	var other bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM item_events WHERE item_id = $1 AND NOT (
		event_type IN ('CREATED', 'LOCKED', 'UNLOCKED', 'TEST_MARKED')
		OR (event_type = 'MOVED' AND from_location = 'BAG' AND to_location = 'BAG' AND amount_before = amount_after)))`,
		itemID).Scan(&other)
	if err != nil {
		return false, fmt.Errorf("shopdb: history of item %d: %w", itemID, err)
	}
	return !other, nil
}

// ActivatedMaps lists the maps of the waystones the character activated
// (landmark_discoveries.map_id; the city pharmacy's tier, 24 §4); an
// ordinary landmark's discovery (waystone false, P2-S07e) does not count.
func ActivatedMaps(ctx context.Context, q Querier, character int64) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT map_id FROM landmark_discoveries WHERE character_id = $1 AND waystone`, character)
	if err != nil {
		return nil, fmt.Errorf("shopdb: waystone maps of %d: %w", character, err)
	}
	maps, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("shopdb: waystone maps of %d: %w", character, err)
	}
	return maps, nil
}
