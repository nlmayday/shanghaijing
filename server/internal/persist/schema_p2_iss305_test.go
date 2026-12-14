package persist_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// ISS-305① schema (00036): the starter weapon grant. Its command is
// STARTER_GRANT in both request tables, its instances are source STARTER
// (not a test mark) and its CREATED ledger rows are found by business ID.
func TestStarterGrantSchema(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "character request", exec(t, f, `INSERT INTO asset_requests (character_id, request_id, sub_key, operation,
		request_hash, status, result, root_event_id, config_hash, accepted_at, committed_at, retain_until)
		VALUES ($1, 'starter:11:qr_e', '', 'STARTER_GRANT', 'h', 'SUCCESS', '\x00', 'starter:11:qr_e', 'cfg', $2, $2,
		$2::timestamptz + interval '1 day')`, charA, s03t0))
	wantOK(t, "account request", exec(t, f, `INSERT INTO account_asset_requests (account_id, request_id, sub_key, operation,
		request_hash, status, result, root_event_id, config_hash, accepted_at, committed_at, retain_until)
		VALUES ($1, 'starter:a', '', 'STARTER_GRANT', 'h', 'SUCCESS', '\x00', 'starter:a', 'cfg', $2, $2,
		$2::timestamptz + interval '1 day')`, acctA, s03t0))
	wantOK(t, "starter item", exec(t, f, `INSERT INTO items (item_id, kind, template_id, amount, binding, bound_owner_id,
		source_class, root_event_id, location, container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (8001, 'EQUIPMENT', 'eq_lq_wpn_qm', 1, 'CHARACTER', $1, 'STARTER', 'starter:11:qr_e', 'BAG', $2, 'BAG', 0,
		$1, $3, $3)`, charA, bagA, s03t0))
	var marked bool
	if err := f.Pool.QueryRow(context.Background(), `SELECT test_marked FROM items WHERE item_id = 8001`).Scan(&marked); err != nil {
		t.Fatal(err)
	}
	if marked {
		t.Error("a STARTER instance is test-marked")
	}
	wantCode(t, "unknown source", exec(t, f, `UPDATE items SET source_class = 'STARTER_X' WHERE item_id = 8001`), codeCheck)
	var idx int
	if err := f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_indexes
		WHERE schemaname = current_schema() AND tablename = 'item_events' AND indexname = 'item_events_starter_idx'`).Scan(&idx); err != nil {
		t.Fatal(err)
	}
	if idx != 1 {
		t.Error("no index for the starter ledger lookup")
	}
}
