package itemdb_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

var t0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

// Seeded owners: two accounts with one character each; character A has a
// 30-slot bag, a 40-slot warehouse and the equipped container; B a bag.
const (
	acctA  = int64(1)
	acctB  = int64(2)
	charA  = int64(11)
	charB  = int64(12)
	bagA   = int64(101)
	whA    = int64(102)
	eqA    = int64(103)
	bagB   = int64(104)
	bagCap = 30
)

func seed(t *testing.T, f *persisttest.Fixture) {
	t.Helper()
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed %q: %v", sql, err)
		}
	}
	for i, a := range []int64{acctA, acctB} {
		exec(`INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, a, t0)
		exec(`INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', $3, '{}', $3, $4, $4)`,
			[]int64{charA, charB}[i], a, []string{"甲", "乙"}[i], t0)
	}
	for _, c := range []struct {
		id   int64
		kind string
		char int64
		cap  int
	}{{bagA, "BAG", charA, bagCap}, {whA, "CHAR_WAREHOUSE", charA, 40}, {eqA, "EQUIPPED", charA, 10}, {bagB, "BAG", charB, bagCap}} {
		exec(`INSERT INTO containers (container_id, kind, owner_character_id, capacity, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $5)`, c.id, c.kind, c.char, c.cap, t0)
	}
}

func newOp(root string, seq *id.Sequence) *instance.Op {
	return &instance.Op{RequestID: "req-" + root, RootEventID: root, BusinessType: "TEST_CASE", BusinessID: root,
		ConfigHash: "cfg-1", Character: charA, Account: acctA, Now: t0, IDs: seq}
}

// inTx runs fn on a store over one transaction and commits only when fn
// succeeds, as the asset command executor will.
func inTx(t *testing.T, f *persisttest.Fixture, fn func(*itemdb.Store) error) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	tx, err := f.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := fn(itemdb.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func bagPlace(slot int) instance.Place {
	return instance.InSlot(instance.LocBag, bagA, "BAG", slot, charA)
}

func material(itemID int64, amount int64, slot int) instance.Item {
	return instance.Item{ID: itemID, Kind: instance.KindStack, TemplateID: "mat_iron", Amount: amount,
		Binding: instance.Unbound, Source: instance.Source{Class: "NATURAL", MapID: "w01"}, RootEventID: "drop:death-1:1",
		Place: bagPlace(slot)}
}

func sword(itemID int64, slot int) (instance.Item, *instance.Equipment) {
	it := instance.Item{ID: itemID, Kind: instance.KindEquipment, TemplateID: "eq_sword_01", Amount: 1,
		Binding: instance.Unbound, Source: instance.Source{Class: "NATURAL", MapID: "w01"}, RootEventID: "drop:death-2:1",
		Place: bagPlace(slot)}
	eq := &instance.Equipment{ItemLevel: 10, Node: 1, SlotID: "weapon", QualityID: "q_ling", AptitudeBandID: "apt_normal",
		AptitudeMicro: 1_050_000, Affixes: []instance.Affix{{AffixID: "atk_pct", Tier: 3, Value: 120}}, BaseShare: 4500,
		RuleVersion: "gen-v1", SeedBranch: "RNG_GEN/7"}
	return it, eq
}

// create commits one new instance.
func create(t *testing.T, f *persisttest.Fixture, seq *id.Sequence, it instance.Item, eq *instance.Equipment) instance.Item {
	t.Helper()
	var got instance.Item
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		var err error
		got, err = instance.Create(context.Background(), tx, newOp(it.RootEventID, seq), it, eq)
		return err
	}); err != nil {
		t.Fatalf("create %d: %v", it.ID, err)
	}
	return got
}

// load reads an instance outside any command.
func load(t *testing.T, f *persisttest.Fixture, itemID int64) instance.Item {
	t.Helper()
	var got instance.Item
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		m, err := tx.Lock(context.Background(), itemID)
		got = m[itemID]
		return err
	}); err != nil {
		t.Fatalf("load %d: %v", itemID, err)
	}
	return got
}

func count(t *testing.T, f *persisttest.Fixture, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return n
}

func reconcile(t *testing.T, f *persisttest.Fixture) {
	t.Helper()
	if err := inTx(t, f, func(tx *itemdb.Store) error {
		mm, err := tx.Reconcile(context.Background())
		if err == nil && len(mm) != 0 {
			t.Errorf("BASE-B01 reconciliation: %+v", mm)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}
