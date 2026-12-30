package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// Database tests (P2-D12): a temporary schema with every migration
// (persisttest), seeded with straight SQL as the asset kernel writes it,
// then corrupted by hand. Skipped without SHJ_TEST_DATABASE_URL.

var dbT0 = asOf.Add(-time.Hour)

func mustExec(t *testing.T, f *persisttest.Fixture, sql string, args ...any) {
	t.Helper()
	if _, err := f.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

type seeder struct {
	t       *testing.T
	f       *persisttest.Fixture
	event   int64
	entryID int64
}

func (s *seeder) item(id int64, kind, source, loc string, amount int64, container, slot, ref, owner any) {
	s.t.Helper()
	ckind := any(nil)
	if container != nil {
		ckind = "BAG"
	}
	mustExec(s.t, s.f, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id,
		location, container_id, container_kind, slot, location_ref_id, owner_character_id, created_at, updated_at)
		VALUES ($1, $2, 'tpl', $3, 'UNBOUND', $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)`,
		id, kind, amount, source, fmt.Sprintf("root:%d", id), loc, container, ckind, slot, ref, owner, dbT0)
}

func (s *seeder) itemEvent(item int64, typ string, from any, to string, before, after int64) {
	s.t.Helper()
	s.businessEvent(item, typ, from, to, before, after, nil, nil)
}

// businessEvent is a ledger row of a business (KILL_SETTLEMENT + death event
// for a kill drop).
func (s *seeder) businessEvent(item int64, typ string, from any, to string, before, after int64, business, id any) {
	s.t.Helper()
	s.event++
	mustExec(s.t, s.f, `INSERT INTO item_events (event_id, item_id, seq, event_type, from_location, to_location,
		amount_before, amount_after, request_id, root_event_id, business_type, business_id, config_hash, created_at)
		VALUES ($1, $2, 1, $3, $4, $5, $6, $7, $8, $8, $9, $10, 'cfg', $11)`,
		s.event, item, typ, from, to, before, after, fmt.Sprintf("req:%d", s.event), business, id, dbT0)
}

func (s *seeder) entry(wallet int64, dir string, amount, before int64, business, source string, sink, origin any) {
	s.t.Helper()
	s.entryID++
	after := before + amount
	if dir == "DEBIT" {
		after = before - amount
	}
	mustExec(s.t, s.f, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
		balance_before, balance_after, business_type, business_id, leg, source_class, sink_subclass,
		origin_source_class, request_id, root_event_id, config_hash, created_at)
		VALUES ($1, $2, 'spirit_stone', $3, $4, $5, $6, $7, $8, 'l', $9, $10, $11, $8, $8, 'cfg', $12)`,
		s.entryID, wallet, dir, amount, before, after, business, fmt.Sprintf("biz:%d", s.entryID), source, sink, origin, dbT0)
}

func (s *seeder) drop(id, item int64, seq int, expires time.Time) {
	s.t.Helper()
	mustExec(s.t, s.f, `INSERT INTO ground_drops (drop_id, death_event_id, draw_seq, item_id, roll_kind, map_id,
		map_instance, pos_x_mm, pos_y_mm, state, owner_kind, expires_at, monster_entity_id, created_at)
		VALUES ($1, 'death:1', $2, $3, 'MATERIAL', 'w01', 'w01#1', 0, 0, 'PUBLIC', 'NONE', $4, 1, $5)`,
		id, seq, item, expires, dbT0)
}

func (s *seeder) buyback(id, item, seq int64, expires time.Time) {
	s.t.Helper()
	mustExec(s.t, s.f, `INSERT INTO buyback_entries (buyback_entry_id, character_id, item_id, fifo_seq, state, price,
		liability_settled, currency_id, sale_request_id, sold_at, expires_at)
		VALUES ($1, 11, $2, $3, 'BUYBACK_AVAILABLE', 0, 0, 'spirit_stone', $4, $5, $6)`,
		id, item, seq, fmt.Sprintf("sell:%d", id), dbT0.Add(-24*time.Hour), expires)
}

// seedClean writes a consistent store: a natural stack in a bag, a natural
// drop on the ground, a store piece in buyback, a GM stack of a test
// account, and one wallet with a kill credit, an NPC sale and a shop buy.
func seedClean(t *testing.T, f *persisttest.Fixture) *seeder {
	s := &seeder{t: t, f: f}
	mustExec(t, f, `INSERT INTO accounts (account_id, is_test, created_at, updated_at) VALUES (1, false, $1, $1), (2, true, $1, $1)`, dbT0)
	mustExec(t, f, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
		create_request_id, created_at, updated_at) VALUES (11, 1, 0, 'qmj', '甲', '{}', 'c11', $1, $1),
		(12, 2, 0, 'qmj', '乙', '{}', 'c12', $1, $1)`, dbT0)
	mustExec(t, f, `INSERT INTO containers (container_id, kind, owner_character_id, capacity, created_at, updated_at)
		VALUES (101, 'BAG', 11, 30, $1, $1), (102, 'BAG', 12, 30, $1, $1)`, dbT0)
	mustExec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node, seed_version,
		participants, qualification, owner_kind, plan_hash, config_hash, killed_at, committed_at)
		VALUES ('death:1', 'w01', 'm108', 1, 'v1', '[]', '{}', 'NONE', 'p', 'cfg', $1, $1)`, dbT0)

	s.item(1, "STACK", "NATURAL", "BAG", 5, 101, 0, nil, 11)
	s.businessEvent(1, "CREATED", nil, "BAG", 0, 5, "TUTORIAL_REWARD", "tut:1") // NATURAL, no kill root
	s.item(2, "EQUIPMENT", "NATURAL", "GROUND", 1, nil, nil, 501, nil)
	s.businessEvent(2, "CREATED", nil, "GROUND", 0, 1, "KILL_SETTLEMENT", "death:1")
	s.drop(501, 2, 1, asOf.Add(time.Hour))
	s.item(3, "EQUIPMENT", "STORE", "NPC_BUYBACK_ESCROW", 1, nil, nil, 601, 11)
	s.itemEvent(3, "CREATED", nil, "BAG", 0, 1)
	s.itemEvent(3, "MOVED", "BAG", "NPC_BUYBACK_ESCROW", 1, 1)
	s.buyback(601, 3, 1, asOf.Add(time.Hour))
	s.item(4, "STACK", "GM", "BAG", 9, 102, 0, nil, 12)
	s.itemEvent(4, "CREATED", nil, "BAG", 0, 9)

	mustExec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, created_at, updated_at)
		VALUES (801, 11, 'spirit_stone', 110, $1, $1)`, dbT0)
	s.entry(801, "CREDIT", 100, 0, "KILL_SETTLEMENT", "NATURAL", nil, nil)
	s.entry(801, "CREDIT", 30, 100, "SHOP_SELL", "VENDOR_SALE", nil, "NATURAL")
	s.entry(801, "DEBIT", 20, 130, "SHOP_BUY", "SINK", "NPC_SHOP", nil)
	return s
}

func readFixture(t *testing.T, f *persisttest.Fixture) (State, Flows, ReadInfo) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	st, fl, info, err := Read(ctx, f.Pool, ReadInput{Window: Window{Until: asOf}, AsOf: asOf, Grace: grace})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return st, fl, info
}

func TestDBCleanFixtureAndFaults(t *testing.T) {
	f := persisttest.New(t)
	s := seedClean(t, f)

	st, fl, info := readFixture(t, f)
	if fs := Check(st); len(fs) != 0 {
		t.Fatalf("clean fixture: %+v, want none", fs)
	}
	if info.ReadOnly != "on" {
		t.Errorf("transaction_read_only %q, want on", info.ReadOnly)
	}
	src := SummarizeSources(fl.Items)
	// ISS-396①: only the kill drop is natural output; the NATURAL stack of a
	// tutorial reward is listed apart.
	if src.NaturalPieces != 1 {
		t.Errorf("natural pieces %d, want 1 (rows %+v)", src.NaturalPieces, src.Rows)
	}
	for _, r := range src.Rows {
		if r.Source == "NATURAL" && !r.KillRoot && (r.Group != GroupNaturalNonKill || r.Pieces != 5) {
			t.Errorf("non-kill NATURAL row %+v, want group %s with 5 pieces", r, GroupNaturalNonKill)
		}
	}
	if info.SoulsChecked {
		t.Error("no soul instance table yet: the soul red line must say it was not checked")
	}
	cur := SummarizeCurrency(fl.Wallet).Totals[stone]
	if cur[KindNew] != 100 || cur[KindVendorSale] != 30 || cur[KindRecycle] != 20 {
		t.Errorf("stone totals %+v, want new 100, vendor sale 30, recycle 20", cur)
	}
	if len(fl.ConfigHashes) != 1 || fl.ConfigHashes[0].Hash != "cfg" {
		t.Errorf("config hashes %+v, want [cfg]", fl.ConfigHashes)
	}

	// The eight faults, each on its own rows.
	s.drop(502, 1, 2, asOf.Add(time.Hour)) // a live drop claims the bag stack
	s.item(10, "STACK", "NATURAL", "GROUND", 1, nil, nil, 999, nil)
	s.itemEvent(10, "CREATED", nil, "GROUND", 0, 1)
	mustExec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, created_at, updated_at)
		VALUES (802, 11, 'xuan_yu', 50, $1, $1)`, dbT0)
	mustExec(t, f, `ALTER TABLE wallets DROP CONSTRAINT wallets_balance_non_negative`)
	mustExec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, created_at, updated_at)
		VALUES (803, 12, 'spirit_stone', -10, $1, $1)`, dbT0)
	s.item(11, "STACK", "NATURAL", "BAG", 1, 101, 2, nil, 11) // no ledger row at all
	s.item(12, "STACK", "NATURAL", "BAG", 5, 101, 3, nil, 11)
	s.itemEvent(12, "CREATED", nil, "BAG", 0, 3)
	s.item(13, "STACK", "NATURAL", "GROUND", 1, nil, nil, 503, nil)
	s.itemEvent(13, "CREATED", nil, "GROUND", 0, 1)
	s.drop(503, 13, 3, asOf.Add(-time.Hour))
	s.item(14, "EQUIPMENT", "STORE", "NPC_BUYBACK_ESCROW", 1, nil, nil, 604, 11)
	s.itemEvent(14, "CREATED", nil, "NPC_BUYBACK_ESCROW", 0, 1)
	s.buyback(604, 14, 2, asOf.Add(-time.Hour))

	st, _, _ = readFixture(t, f)
	fs := Check(st)
	for _, w := range []struct {
		cat     Category
		subject string
	}{
		{CatTwoPlaces, "item 1"}, {CatNoPlace, "item 10"}, {CatWalletSum, "wallet 802"},
		{CatNegative, "wallet 803"}, {CatNoGenesis, "item 11"}, {CatStackLedger, "item 12"},
		{CatGroundOverdue, "drop 503"}, {CatBuybackOverdue, "buyback 604"},
	} {
		if !slices.Contains(subjects(fs, w.cat), w.subject) {
			t.Errorf("%s: %s not found in %+v", w.cat, w.subject, fs)
		}
	}
}

// ISS-407⑤: an instance a test account holds without the test mark is a
// discrepancy; the clean fixture's test account holds only a marked (GM)
// stack, so it has none.
func TestDBTestAccountUnmarkedInstance(t *testing.T) {
	f := persisttest.New(t)
	s := seedClean(t, f)
	s.item(20, "STACK", "NATURAL", "BAG", 2, 102, 1, nil, 12)
	s.itemEvent(20, "CREATED", nil, "BAG", 0, 2)
	s.item(21, "STACK", "NATURAL", "BAG", 2, 102, 2, nil, 12)
	s.itemEvent(21, "CREATED", nil, "BAG", 0, 2)
	mustExec(t, f, `UPDATE items SET test_marked = true WHERE item_id = 21`)
	st, _, _ := readFixture(t, f)
	fs := Check(st)
	if got := subjects(fs, CatTestUnmarked); !slices.Equal(got, []string{"item 20"}) {
		t.Fatalf("unmarked test-account instances %v, want [item 20]; findings %+v", got, fs)
	}
	if got := categories(fs); !slices.Equal(got, []Category{CatTestUnmarked}) {
		t.Errorf("categories %v, want only %s", got, CatTestUnmarked)
	}
}

// The tool only reads: its transaction is READ ONLY, a write fails.
func TestDBReadTransactionRejectsWrites(t *testing.T) {
	f := persisttest.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	tx, err := beginReadOnly(ctx, f.Pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES (1, now(), now())`)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "25006" {
		t.Fatalf("write in the reconcile transaction: %v, want SQLSTATE 25006 read_only_sql_transaction", err)
	}
}

// ISS-408⑤: the capacities come with the realm node (no progress row is
// node 1) and the account's test flag; the formal character's bag is
// judged, the test character's is not.
func TestDBCapacityOfFormalCharacters(t *testing.T) {
	f := persisttest.New(t)
	seedClean(t, f)
	st, _, _ := readFixture(t, f)
	st.FreeCapacity = freeCap
	if got := subjects(Check(st), CatCapacity); !slices.Equal(got, []string{"container 101"}) {
		t.Fatalf("capacity findings %v, want [container 101] (30 at node 1)", got)
	}
	mustExec(t, f, `INSERT INTO character_progress (character_id, realm_node, updated_at) VALUES (11, 5, $1)`, dbT0)
	mustExec(t, f, `UPDATE containers SET capacity = 70, version = version + 1 WHERE container_id = 101`)
	st, _, _ = readFixture(t, f)
	st.FreeCapacity = freeCap
	if got := subjects(Check(st), CatCapacity); len(got) != 0 {
		t.Fatalf("capacity findings %v at node 5 with 70, want none", got)
	}
}
