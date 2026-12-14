package persist_test

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B10 schema (00032–00033): shop orders and purchase counters.

func insertOrder(t *testing.T, f *persisttest.Fixture, order int64, req string, unit, qty, total int64, state string, undoReq any) error {
	t.Helper()
	return exec(t, f, `INSERT INTO shop_orders (order_id, character_id, request_id, shop_id, offer_id, offer_version,
		unit_price, quantity, total_price, currency_id, state, undo_until, undo_request_id, item_ids, item_amounts, merged,
		period_start, committed_at, undone_at)
		VALUES ($1, $2, $3, 's', 'o', 1, $4, $5, $6, 'spirit_stone', $7, $8, $9, '{1}', '{1}', false, $10, $10,
		CASE WHEN $7 = 'UNDONE' THEN $10::timestamptz END)`,
		order, charA, req, unit, qty, total, state, s03t0.Add(5*time.Minute), undoReq, s03t0)
}

// shop_orders (00032): one order per character request, the total is the
// unit price times the quantity, UNDONE exactly with its undo request, an
// undo request undoes one order.
func TestShopOrdersConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "order", insertOrder(t, f, 1, "r1", 15, 2, 30, "COMPLETED", nil))
	wantCode(t, "same request again", insertOrder(t, f, 2, "r1", 15, 2, 30, "COMPLETED", nil), codeUnique)
	wantCode(t, "total not unit × quantity", insertOrder(t, f, 2, "r2", 15, 2, 31, "COMPLETED", nil), codeCheck)
	wantCode(t, "zero quantity", insertOrder(t, f, 2, "r2", 15, 0, 0, "COMPLETED", nil), codeCheck)
	wantCode(t, "undone without undo request", insertOrder(t, f, 2, "r2", 15, 2, 30, "UNDONE", nil), codeCheck)
	wantCode(t, "completed with undo request", insertOrder(t, f, 2, "r2", 15, 2, 30, "COMPLETED", "u1"), codeCheck)
	wantCode(t, "unknown state", insertOrder(t, f, 2, "r2", 15, 2, 30, "LOST", nil), codeCheck)
	wantOK(t, "free order", insertOrder(t, f, 2, "r2", 0, 1, 0, "COMPLETED", nil))
	wantOK(t, "undo", exec(t, f, `UPDATE shop_orders SET state = 'UNDONE', undo_request_id = 'u1', undone_at = $1
		WHERE order_id = 1`, s03t0))
	wantCode(t, "one undo request undoes one order", exec(t, f, `UPDATE shop_orders SET state = 'UNDONE',
		undo_request_id = 'u1', undone_at = $1 WHERE order_id = 2`, s03t0), codeUnique)
	wantCode(t, "undone order is frozen", exec(t, f, `UPDATE shop_orders SET state = 'COMPLETED', undo_request_id = NULL,
		undone_at = NULL WHERE order_id = 1`), codeRestrict)
	wantCode(t, "orders are not deleted", exec(t, f, `DELETE FROM shop_orders WHERE order_id = 2`), codeRestrict)
}

// shop_purchase_counters (00033): one row per scope, owner, offer and
// period; the count never goes negative; a stock row has owner 0.
func TestShopCountersConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	ins := func(scope string, owner, n int64) error {
		return exec(t, f, `INSERT INTO shop_purchase_counters (scope, owner_id, offer_id, period_start, purchased, reset_at,
			updated_at) VALUES ($1, $2, 'o', $3, $4, $5, $3)`, scope, owner, s03t0, n, s03t0.Add(24*time.Hour))
	}
	wantOK(t, "character counter", ins("CHARACTER", charA, 1))
	wantCode(t, "same period again", ins("CHARACTER", charA, 2), codeUnique)
	wantOK(t, "account counter", ins("ACCOUNT", acctA, 0))
	wantOK(t, "stock counter", ins("STOCK", 0, 3))
	wantCode(t, "stock with an owner", ins("STOCK", 5, 1), codeCheck)
	wantCode(t, "character without owner", ins("CHARACTER", 0, 1), codeCheck)
	wantCode(t, "unknown scope", ins("GUILD", 1, 1), codeCheck)
	wantCode(t, "negative count", exec(t, f, `UPDATE shop_purchase_counters SET purchased = -1 WHERE scope = 'CHARACTER'`), codeCheck)
}
