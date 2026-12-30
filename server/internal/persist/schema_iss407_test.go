package persist_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

const iss407Migration = "_items_test_mark_owner.sql"

// markRows lists items as "id:test_marked", by ID.
func markRows(t *testing.T, f *persisttest.Fixture) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	rows, err := f.Pool.Query(ctx, `SELECT item_id || ':' || test_marked FROM items ORDER BY item_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(got, ",")
}

func countOf(t *testing.T, f *persisttest.Fixture, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

// seedISS407 puts, before the migration, account A (test) with a bag
// item, an account warehouse item and a consumed item; account B (regular)
// with a bag item; and an ownerless ground item. Each live item has its
// CREATED ledger row.
func seedISS407(t *testing.T, f *persisttest.Fixture) {
	t.Helper()
	seedOwners(t, f)
	mustExec(t, f, `UPDATE accounts SET is_test = true WHERE account_id = $1`, acctA)
	wantOK(t, "A bag", insertItem(t, f, bagItem(7001, 0)))
	wh := item{id: 7002, kind: "STACK", amount: 4, location: "ACCOUNT_WAREHOUSE", container: acctWh,
		ckind: "ACCOUNT_WAREHOUSE", slot: 0, ownerAcct: acctA, root: "kill:1"}
	wantOK(t, "A account warehouse", insertItem(t, f, wh))
	used := item{id: 7003, kind: "STACK", amount: 1, location: "CONSUMED", ownerChar: charA, root: "kill:1"}
	wantOK(t, "A consumed", insertItem(t, f, used))
	b := bagItem(7004, 0)
	b.container, b.ownerChar = bagB, charB
	wantOK(t, "B bag", insertItem(t, f, b))
	wantOK(t, "ground", insertItem(t, f, groundItem(7005, 9405)))
	for i, it := range []struct {
		id     int64
		loc    string
		cont   any
		slot   any
		ref    any
		amount int64
	}{{7001, "BAG", bagA, 0, nil, 1}, {7002, "ACCOUNT_WAREHOUSE", acctWh, 0, nil, 4},
		{7004, "BAG", bagB, 0, nil, 1}, {7005, "GROUND", nil, nil, 9405, 1}} {
		mustExec(t, f, `INSERT INTO item_events (event_id, item_id, seq, event_type, to_location, to_container_id,
			to_slot, to_ref_id, amount_before, amount_after, request_id, root_event_id, config_hash, created_at)
			VALUES ($1, $2, 1, 'CREATED', $3, $4, $5, $6, 0, $7, 'r', 'kill:1', 'cfg', $8)`,
			int64(70+i), it.id, it.loc, it.cont, it.slot, it.ref, it.amount, s03t0)
	}
}

// ISS-407③ (总指挥 2026-12-31): the migration marks every live instance a
// test account holds (character or account warehouse) and leaves a
// TEST_MARKED ledger row per instance under migration:ISS-407; regular
// accounts' instances, ground drops and terminal rows are untouched; a
// second run changes nothing.
func TestISS407BackfillMarksTestAccountInstances(t *testing.T) {
	t.Parallel()
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	at := migrationIndex(t, migs, iss407Migration)
	f := persisttest.NewWithMigrations(t, migs[:at])
	seedISS407(t, f)
	sql := migs[at].SQL
	mustExec(t, f, sql)
	want := "7001:true,7002:true,7003:false,7004:false,7005:false"
	if got := markRows(t, f); got != want {
		t.Fatalf("after backfill\n got %s\nwant %s", got, want)
	}
	if n := countOf(t, f, `SELECT count(*) FROM item_events WHERE event_type = 'TEST_MARKED'
		AND request_id = 'migration:ISS-407' AND root_event_id = 'migration:ISS-407' AND seq = 1
		AND amount_before = amount_after AND from_location = to_location`); n != 2 {
		t.Errorf("TEST_MARKED ledger rows %d, want 2", n)
	}
	if n := countOf(t, f, `SELECT count(*) FROM item_events e JOIN items i USING (item_id)
		WHERE e.event_type = 'TEST_MARKED' AND (e.to_location <> i.location
			OR e.to_container_id IS DISTINCT FROM i.container_id OR e.to_slot IS DISTINCT FROM i.slot
			OR e.amount_after <> i.amount)`); n != 0 {
		t.Errorf("%d TEST_MARKED rows disagree with the instance's place", n)
	}
	events := countOf(t, f, `SELECT count(*) FROM item_events`)
	mustExec(t, f, sql)
	if got := markRows(t, f); got != want {
		t.Fatalf("second run changed marks: %s", got)
	}
	if n := countOf(t, f, `SELECT count(*) FROM item_events`); n != events {
		t.Errorf("second run wrote ledger rows: %d → %d", events, n)
	}
}

// After the migration test_marked is a stored column: GM and TEST sources
// are always marked, any source may be marked, and a mark never clears.
func TestISS407TestMarkOnlyAdds(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "plain instance", insertItem(t, f, bagItem(7101, 0)))
	if got := markRows(t, f); got != "7101:false" {
		t.Fatalf("natural instance %s", got)
	}
	wantOK(t, "mark a natural instance", exec(t, f, `UPDATE items SET test_marked = true WHERE item_id = 7101`))
	wantCode(t, "clear the mark", exec(t, f, `UPDATE items SET test_marked = false WHERE item_id = 7101`), codeRestrict)
	wantOK(t, "move a marked instance", exec(t, f, `UPDATE items SET slot = 3 WHERE item_id = 7101`))
	wantOK(t, "GM instance", exec(t, f, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class,
		root_event_id, location, container_id, container_kind, slot, owner_character_id, test_marked, created_at,
		updated_at) VALUES (7102, 'STACK', 'tpl', 1, 'UNBOUND', 'GM', 'gm:1', 'BAG', $1, 'BAG', 1, $2, false, $3, $3)`,
		bagA, charA, s03t0))
	if got := markRows(t, f); got != "7101:true,7102:true" {
		t.Fatalf("marks %s", got)
	}
}
