package persist_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-S03 schema constraint tests share these helpers: a fixed clock value and
// SQLSTATE checks. They write straight SQL on purpose: the point is that the
// database alone rejects the bad rows, whatever the application code does.

var s03t0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

const (
	codeUnique     = "23505" // unique_violation
	codeCheck      = "23514" // check_violation
	codeForeignKey = "23503" // foreign_key_violation
	codeRestrict   = "23001" // restrict_violation (append-only guard)
)

// Fixed IDs for the rows every test needs.
const (
	acctA  = int64(1)
	acctB  = int64(2)
	charA  = int64(11)
	charB  = int64(12)
	bagA   = int64(101)
	whA    = int64(102)
	eqA    = int64(103)
	bagB   = int64(104)
	acctWh = int64(105)
)

func exec(t *testing.T, f *persisttest.Fixture, sql string, args ...any) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	_, err := f.Pool.Exec(ctx, sql, args...)
	return err
}

func mustExec(t *testing.T, f *persisttest.Fixture, sql string, args ...any) {
	t.Helper()
	if err := exec(t, f, sql, args...); err != nil {
		t.Fatalf("setup %q: %v", sql, err)
	}
}

// wantCode asserts that err is a PostgreSQL error with the given SQLSTATE.
func wantCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		t.Errorf("%s: got %v, want SQLSTATE %s", what, err, code)
		return
	}
	if pg.Code != code {
		t.Errorf("%s: got SQLSTATE %s (%s), want %s", what, pg.Code, pg.Message, code)
	}
}

func wantOK(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: unexpected error %v", what, err)
	}
}

// seedOwners creates two accounts with one character each and, for
// character A, a bag, a character warehouse and the equipped container; for
// character B a bag; for account A the account warehouse.
func seedOwners(t *testing.T, f *persisttest.Fixture) {
	t.Helper()
	for _, a := range []int64{acctA, acctB} {
		mustExec(t, f, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, a, s03t0)
	}
	for i, c := range []int64{charA, charB} {
		mustExec(t, f, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', $3, '{}', $3, $4, $4)`,
			c, []int64{acctA, acctB}[i], []string{"甲", "乙"}[i], s03t0)
	}
	containers := []struct {
		id    int64
		kind  string
		char  any
		acct  any
		limit int
	}{
		{bagA, "BAG", charA, nil, 30},
		{whA, "CHAR_WAREHOUSE", charA, nil, 40},
		{eqA, "EQUIPPED", charA, nil, 10},
		{bagB, "BAG", charB, nil, 30},
		{acctWh, "ACCOUNT_WAREHOUSE", nil, acctA, 40},
	}
	for _, c := range containers {
		mustExec(t, f, `INSERT INTO containers (container_id, kind, owner_character_id, owner_account_id, capacity,
			created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $6)`, c.id, c.kind, c.char, c.acct, c.limit, s03t0)
	}
}

// item is one row of items with only the fields the tests vary.
type item struct {
	id        int64
	kind      string // EQUIPMENT or STACK
	amount    int64
	location  string
	container any // container_id
	ckind     any // container_kind
	slot      any
	equipSlot any
	ref       any // location_ref_id
	ownerChar any
	ownerAcct any
	root      string
}

func bagItem(id int64, slot int) item {
	return item{id: id, kind: "EQUIPMENT", amount: 1, location: "BAG", container: bagA, ckind: "BAG",
		slot: slot, ownerChar: charA, root: "kill:1"}
}

func groundItem(id, drop int64) item {
	return item{id: id, kind: "EQUIPMENT", amount: 1, location: "GROUND", ref: drop, root: "kill:1"}
}

func insertItem(t *testing.T, f *persisttest.Fixture, it item) error {
	t.Helper()
	return exec(t, f, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id,
		location, container_id, container_kind, slot, equip_slot, location_ref_id,
		owner_character_id, owner_account_id, created_at, updated_at)
		VALUES ($1, $2, 'tpl', $3, 'UNBOUND', 'NATURAL', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)`,
		it.id, it.kind, it.amount, it.root, it.location, it.container, it.ckind, it.slot, it.equipSlot, it.ref,
		it.ownerChar, it.ownerAcct, s03t0)
}
