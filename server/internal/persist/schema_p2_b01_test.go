package persist_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B01 and P2-B17: a database migrated to the last P1 migration (00006)
// with real rows moves forward to the latest migration in one run. P1 rows
// stay, existing bot_ accounts become test accounts, the P2 asset tables
// exist, and running the set again applies nothing.
func TestMigrationsForwardFromP1(t *testing.T) {
	t.Parallel()
	migs, err := persist.Embedded()
	if err != nil || len(migs) < 15 || migs[5].Name != "00006_character_world_state.sql" {
		t.Fatalf("embedded migrations: %d %v", len(migs), err)
	}
	f := persisttest.NewWithMigrations(t, migs[:6])
	for i, login := range []string{"bot_0001", "alice"} {
		id := int64(i + 1)
		mustExec(t, f, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, id, s03t0)
		mustExec(t, f, `INSERT INTO account_credentials (credential_id, account_id, method, identifier, secret_hash,
			created_at, updated_at) VALUES ($1, $2, 'PASSWORD', $3, 'x', $4, $4)`, id+100, id, login, s03t0)
	}
	mustExec(t, f, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
		create_request_id, created_at, updated_at) VALUES (11, 2, 0, 'qmj', '甲', '{}', 'r1', $1, $1)`, s03t0)
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	n, err := persist.Migrate(ctx, f.Pool, migs)
	if err != nil || n != len(migs)-6 {
		t.Fatalf("forward run applied %d of %d: %v", n, len(migs)-6, err)
	}
	for _, tbl := range []string{"asset_requests", "containers", "items", "wallets", "wallet_entries",
		"kill_settlements", "equipment_instances", "item_events"} {
		var ok bool
		if err := f.Pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", tbl).Scan(&ok); err != nil || !ok {
			t.Errorf("table %s missing after the forward run (%v)", tbl, err)
		}
	}
	for id, want := range map[int64]bool{1: true, 2: false} {
		var got bool
		if err := f.Pool.QueryRow(ctx, `SELECT is_test FROM accounts WHERE account_id = $1`, id).Scan(&got); err != nil || got != want {
			t.Errorf("account %d is_test %v (%v), want %v", id, got, err, want)
		}
	}
	var name string
	if err := f.Pool.QueryRow(ctx, `SELECT display_name FROM characters WHERE character_id = 11`).Scan(&name); err != nil || name != "甲" {
		t.Errorf("P1 character after the forward run: %q %v", name, err)
	}
	if again, err := persist.Migrate(ctx, f.Pool, migs); err != nil || again != 0 {
		t.Errorf("second run applied %d: %v", again, err)
	}
}

// equipment_instances (00014): one row per equipment instance only — a
// stack cannot carry one, nor can an instance carry two — with integer
// generation inputs and array-shaped affixes.
func TestEquipmentInstancesConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "equipment item", insertItem(t, f, bagItem(8001, 0)))
	stack := bagItem(8002, 1)
	stack.kind, stack.amount = "STACK", 5
	wantOK(t, "stack item", insertItem(t, f, stack))
	insert := func(itemID int64, aptitude int64, affixes string) error {
		return exec(t, f, `INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id,
			aptitude_band_id, aptitude_micro, affixes, base_share, rule_version, seed_branch)
			VALUES ($1, 10, 1, 'weapon', 'q_ling', 'apt_normal', $2, $3::jsonb, 4500, 'gen-v1', 'RNG_GEN/1')`,
			itemID, aptitude, affixes)
	}
	wantOK(t, "generation input of equipment", insert(8001, 1_050_000, `[{"affix_id":"atk","tier":3,"value":120}]`))
	wantCode(t, "second input for one instance", insert(8001, 1_050_000, `[]`), codeUnique)
	wantCode(t, "generation input on a stack", insert(8002, 1_050_000, `[]`), codeForeignKey)
	wantCode(t, "input for a missing item", insert(8999, 1_050_000, `[]`), codeForeignKey)
	wantOK(t, "third item", insertItem(t, f, bagItem(8003, 2)))
	wantCode(t, "zero aptitude", insert(8003, 0, `[]`), codeCheck)
	wantCode(t, "affixes not an array", insert(8003, 1_000_000, `{"atk":1}`), codeCheck)
	wantCode(t, "turning the equipment row's item into a stack",
		exec(t, f, `UPDATE items SET kind = 'STACK' WHERE item_id = 8001`), codeForeignKey)
}

// item_events (00015): append-only, one row per root event, instance and
// step, CREATED without a source location and every other type with one,
// locations limited to the §3 names. Terminal items are frozen.
func TestItemEventsLedgerAndTerminalGuard(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "item", insertItem(t, f, bagItem(8101, 0)))
	ins := func(eventID int64, seq int, typ string, from any, to string) error {
		return exec(t, f, `INSERT INTO item_events (event_id, item_id, seq, event_type, from_location, to_location,
			amount_before, amount_after, request_id, root_event_id, config_hash, created_at)
			VALUES ($1, 8101, $2, $3, $4, $5, 0, 1, 'req-1', 'drop:d1', 'cfg', $6)`, eventID, seq, typ, from, to, s03t0)
	}
	wantOK(t, "CREATED", ins(1, 1, "CREATED", nil, "BAG"))
	wantCode(t, "same root, item and step again", ins(2, 1, "MOVED", "BAG", "BAG"), codeUnique)
	wantCode(t, "CREATED with a source location", ins(3, 2, "CREATED", "GROUND", "BAG"), codeCheck)
	wantCode(t, "MOVED without a source location", ins(4, 3, "MOVED", nil, "BAG"), codeCheck)
	wantCode(t, "unknown target location", ins(5, 4, "MOVED", "BAG", "BACKPACK"), codeCheck)
	wantCode(t, "ledger rows are not rewritten", exec(t, f, `UPDATE item_events SET amount_after = 9 WHERE event_id = 1`), codeRestrict)
	wantCode(t, "ledger rows are not deleted", exec(t, f, `DELETE FROM item_events WHERE event_id = 1`), codeRestrict)

	wantOK(t, "live item may end", exec(t, f, `UPDATE items SET location = 'DESTROYED', container_id = NULL,
		container_kind = NULL, slot = NULL WHERE item_id = 8101`))
	wantCode(t, "terminal item cannot come back", exec(t, f, `UPDATE items SET location = 'BAG', container_id = $1,
		container_kind = 'BAG', slot = 0 WHERE item_id = 8101`, bagA), codeRestrict)
	wantCode(t, "terminal item cannot even be relocked", exec(t, f, `UPDATE items SET locked = true WHERE item_id = 8101`), codeRestrict)
}

// item_events.reason (00026, ISS-275① 补充): the ledger row's reason code,
// NULL when there is none (every row before 00026 and every non-refund
// row); a written one is a non-blank code such as DEATH.
func TestItemEventsReason(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "item", insertItem(t, f, bagItem(8201, 0)))
	ins := func(eventID int64, seq int, reason any) error {
		return exec(t, f, `INSERT INTO item_events (event_id, item_id, seq, event_type, from_location, to_location,
			amount_before, amount_after, request_id, root_event_id, reason, config_hash, created_at)
			VALUES ($1, 8201, $2, 'MERGED_IN', 'BAG', 'BAG', 1, 2, 'refund:x', 'compensation:rt1', $3, 'cfg', $4)`,
			eventID, seq, reason, s03t0)
	}
	wantOK(t, "no reason", ins(1, 1, nil))
	wantOK(t, "refund reason", ins(2, 2, "DEATH"))
	wantCode(t, "blank reason", ins(3, 3, ""), codeCheck)
	var got string
	if err := f.Pool.QueryRow(context.Background(), `SELECT reason FROM item_events WHERE event_id = 2`).Scan(&got); err != nil ||
		got != "DEATH" {
		t.Errorf("reason %q %v", got, err)
	}
}
