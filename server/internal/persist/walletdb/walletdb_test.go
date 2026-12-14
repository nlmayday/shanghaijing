// Integration tests of the wallet ledger over PostgreSQL (P2-B02): the
// asset/wallet Ledger on this package's Store, against a temporary schema
// on the dev machine (persist README §3).
package walletdb_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

var t0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

const (
	liveAcct, testAcct = int64(1), int64(2)
	liveChar, testChar = int64(11), int64(12)
	otherChar          = int64(13)
	stone              = "spirit_stone"
)

type recorder struct {
	mu  sync.Mutex
	evs []telemetry.Event
}

func (r *recorder) Emit(ev telemetry.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.evs = append(r.evs, ev)
	return nil
}

func (r *recorder) events() []telemetry.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]telemetry.Event(nil), r.evs...)
}

type env struct {
	f   *persisttest.Fixture
	l   *wallet.Ledger
	rec *recorder
}

func newEnv(t testing.TB) env {
	t.Helper()
	f := persisttest.New(t)
	for _, a := range []int64{liveAcct, testAcct} {
		mustExec(t, f, `INSERT INTO accounts (account_id, is_test, created_at, updated_at) VALUES ($1, $2, $3, $3)`,
			a, a == testAcct, t0)
	}
	for i, c := range []int64{liveChar, testChar, otherChar} {
		acct := []int64{liveAcct, testAcct, liveAcct}[i]
		mustExec(t, f, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, 'qmj', $4, '{}', $4, $5, $5)`,
			c, acct, i, fmt.Sprintf("c%d", c), t0)
	}
	cur, err := wallet.CurrenciesFromRows([]map[string]any{
		{"id": stone, "scope": "CHARACTER"}, {"id": "xuan_jade", "scope": "ACCOUNT"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	l, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(f.Pool), Clock: clock.NewFake(t0), IDs: id.NewSequence(1000),
		Currencies: cur, TestAccounts: accountdb.New(f.Pool), Events: rec})
	if err != nil {
		t.Fatal(err)
	}
	return env{f: f, l: l, rec: rec}
}

func mustExec(t testing.TB, f *persisttest.Fixture, sql string, args ...any) {
	t.Helper()
	if _, err := f.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("setup %q: %v", sql, err)
	}
}

func (e env) open(t testing.TB, char int64) wallet.Wallet {
	t.Helper()
	var w wallet.Wallet
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		w, err = e.l.OpenCharacterWallet(context.Background(), walletdb.WithTx(tx), char, stone)
		return err
	})
	return w
}

func (e env) inTx(t testing.TB, fn func(pgx.Tx) error) {
	t.Helper()
	if err := pgx.BeginFunc(context.Background(), e.f.Pool, fn); err != nil {
		t.Fatal(err)
	}
}

func posting(w int64, dir wallet.Direction, amount int64, biz string) wallet.Posting {
	return wallet.Posting{WalletID: w, Direction: dir, Amount: amount, BusinessType: "TEST_BIZ", BusinessID: biz,
		Leg: fmt.Sprintf("w:%d", w), Counterparty: "npc:shop", Source: wallet.SourceStore, RequestID: "req-" + biz,
		RootEventID: "root-" + biz, ConfigHash: "cfg-1", MapID: "qingqiu"}
}

func (e env) balance(t testing.TB, w int64) int64 {
	t.Helper()
	got, err := e.l.Wallet(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	return got.Balance
}

// P2-B02 测试先行：每次变动写一条不可变分录（币种、方向、金额、变动前后余额、业务类型
// 与业务 ID、分腿、对方、来源分类、请求 ID）；余额等于分录累计。并发 wallet.entry.posted.
func TestEveryChangeWritesOneEntryAndBalanceIsTheirSum(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	if w.ID <= 0 || w.Balance != 0 || w.OwnerKind != wallet.OwnerCharacter || w.OwnerID != liveChar || w.Currency != stone {
		t.Fatalf("opened wallet = %+v", w)
	}
	steps := []wallet.Posting{
		posting(w.ID, wallet.Credit, 120, "b1"), posting(w.ID, wallet.Debit, 45, "b2"),
		posting(w.ID, wallet.Credit, 7, "b3"), posting(w.ID, wallet.Debit, 82, "b4"),
	}
	for _, p := range steps {
		if _, err := e.l.Post(ctx, p); err != nil {
			t.Fatalf("post %s: %v", p.BusinessID, err)
		}
	}
	entries, err := e.l.Entries(ctx, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(steps) {
		t.Fatalf("%d entries, want %d", len(entries), len(steps))
	}
	var sum, prev int64
	for i, en := range entries {
		p := steps[i]
		if en.Currency != stone || en.Direction != p.Direction || en.Amount != p.Amount ||
			en.BusinessType != p.BusinessType || en.BusinessID != p.BusinessID || en.Leg != p.Leg ||
			en.Counterparty != p.Counterparty || en.Source != p.Source || en.RequestID != p.RequestID ||
			en.RootEventID != p.RootEventID || en.ConfigHash != p.ConfigHash || !en.CreatedAt.Equal(t0) {
			t.Errorf("entry %d = %+v, posting %+v", i, en, p)
		}
		if en.BalanceBefore != prev || en.BalanceAfter != prev+en.Signed() {
			t.Errorf("entry %d: before %d after %d, want before %d after %d", i, en.BalanceBefore,
				en.BalanceAfter, prev, prev+en.Signed())
		}
		prev = en.BalanceAfter
		sum += en.Signed()
	}
	if got := e.balance(t, w.ID); got != sum || got != 0 {
		t.Errorf("balance %d, entry sum %d; want both 0", got, sum)
	}
	evs := e.rec.events()
	if len(evs) != len(steps) {
		t.Fatalf("%d wallet.entry.posted events, want %d", len(evs), len(steps))
	}
	checkEvent(t, evs[0], entries[0])
}

func checkEvent(t *testing.T, ev telemetry.Event, en wallet.Entry) {
	t.Helper()
	if ev.Name != "wallet.entry.posted" || ev.Character != liveChar || ev.Account != liveAcct ||
		ev.RequestID != en.RequestID || ev.RootEventID != en.RootEventID || ev.TestMarked ||
		ev.OccurredUnixMs != t0.UnixMilli() {
		t.Errorf("event envelope = %+v", ev)
	}
	want := map[string]any{"entry_id": en.ID, "wallet_owner_type": "CHARACTER", "wallet_owner_id": liveChar,
		"currency": stone, "direction": "CREDIT", "amount": en.Amount, "balance_before": int64(0),
		"balance_after": en.BalanceAfter, "business_type": en.BusinessType, "business_id": en.BusinessID,
		"leg": en.Leg, "counterparty": "npc:shop", "map_id": "qingqiu", "source_class": "STORE", "sub_account": ""}
	got := map[string]any{}
	for _, f := range ev.Fields {
		if f.Kind == telemetry.KindInt {
			got[f.Key] = f.Int
		} else {
			got[f.Key] = f.Str
		}
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("event field %s = %v, want %v", k, got[k], v)
		}
	}
}

// P2-B02 测试先行：同一 business_type + business_id + leg 只能有一条分录.
func TestSameBusinessLegIsWrittenOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	p := posting(w.ID, wallet.Credit, 30, "kill:1")
	if _, err := e.l.Post(ctx, p); err != nil {
		t.Fatal(err)
	}
	again := p
	again.Amount, again.RequestID = 99, "req-other"
	if _, err := e.l.Post(ctx, again); !errors.Is(err, wallet.ErrDuplicateLeg) {
		t.Errorf("same business leg again: got %v, want ErrDuplicateLeg", err)
	}
	if got := e.balance(t, w.ID); got != 30 {
		t.Errorf("balance after rejected duplicate = %d, want 30", got)
	}
	other := p
	other.Leg = "w:other"
	if _, err := e.l.Post(ctx, other); err != nil {
		t.Errorf("another leg of the same business: %v", err)
	}
}

// P2-B02 测试先行：余额不足在锁内检查——两个并发扣款合计超过余额时只有一个成功，余额不为负.
func TestConcurrentDebitsOnlyOneSucceeds(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	for round := range 10 {
		if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 100, fmt.Sprintf("fund-%d", round))); err != nil {
			t.Fatal(err)
		}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() {
				_, errs[i] = e.l.Post(ctx, posting(w.ID, wallet.Debit, 60, fmt.Sprintf("spend-%d-%d", round, i)))
			})
		}
		wg.Wait()
		ok, short := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case errors.Is(err, wallet.ErrInsufficientFunds):
				short++
			default:
				t.Errorf("round %d: unexpected %v", round, err)
			}
		}
		if ok != 1 || short != 1 {
			t.Fatalf("round %d: %d succeeded, %d insufficient; want 1 and 1", round, ok, short)
		}
		if got := e.balance(t, w.ID); got != 40 {
			t.Fatalf("round %d: balance %d, want 40", round, got)
		}
		if _, err := e.l.Post(ctx, posting(w.ID, wallet.Debit, 40, fmt.Sprintf("drain-%d", round))); err != nil {
			t.Fatal(err)
		}
	}
}

// P2-B02 测试先行：数据库层面对余额列有非负约束（无“直接设置余额”的函数见单元测试）.
func TestBalanceColumnHasNonNegativeConstraint(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	// pg_constraint is database-wide: without conrelid the query also sees the
	// same-named constraint of every other test's temporary schema, and one
	// dropped by a parallel test's cleanup mid-query fails with "could not
	// open relation with OID". 'wallets'::regclass resolves via search_path to
	// this fixture's own table.
	var def string
	if err := e.f.Pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conrelid = 'wallets'::regclass AND conname = 'wallets_balance_non_negative'`).Scan(&def); err != nil || def != "CHECK ((balance >= 0))" {
		t.Errorf("wallets_balance_non_negative = %q (%v)", def, err)
	}
	_, err := e.f.Pool.Exec(ctx, `UPDATE wallets SET balance = -1 WHERE wallet_id = $1`, w.ID)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23514" {
		t.Errorf("negative balance written: %v", err)
	}
}

// P2-B02 测试先行：冲正用新分录引用原分录，不改原分录.
func TestReversalIsANewEntryReferencingTheOriginal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	orig, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 50, "sale-1"))
	if err != nil || len(orig) != 1 {
		t.Fatalf("post: %d entries, %v; want 1", len(orig), err)
	}
	rv := wallet.Reversal{EntryID: orig[0].ID, Source: wallet.SourceCompensation, RequestID: "fix-1",
		RootEventID: "case-9", ConfigHash: "cfg-1", TicketID: "T-9", AuditRef: "audit-9"}
	rev, err := e.l.Reverse(ctx, rv)
	if err != nil {
		t.Fatal(err)
	}
	if rev.ReversesEntryID != orig[0].ID || rev.Direction != wallet.Debit || rev.Amount != 50 ||
		rev.BalanceBefore != 50 || rev.BalanceAfter != 0 || rev.Source != wallet.SourceCompensation ||
		rev.ID == orig[0].ID {
		t.Errorf("reversal = %+v", rev.Entry)
	}
	entries, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries %d (%v), want 2", len(entries), err)
	}
	first, was := entries[0], orig[0].Entry
	first.CreatedAt, was.CreatedAt = first.CreatedAt.UTC(), was.CreatedAt.UTC()
	if first != was {
		t.Errorf("original changed: %+v, was %+v", first, orig[0].Entry)
	}
	rv.RequestID = "fix-2"
	if _, err := e.l.Reverse(ctx, rv); !errors.Is(err, wallet.ErrAlreadyReversed) {
		t.Errorf("second reversal: got %v, want ErrAlreadyReversed", err)
	}
	if _, err := e.l.Reverse(ctx, wallet.Reversal{EntryID: 987654, Source: wallet.SourceGM, RequestID: "x",
		RootEventID: "x"}); !errors.Is(err, wallet.ErrEntryNotFound) {
		t.Errorf("reversing a missing entry: got %v, want ErrEntryNotFound", err)
	}
	if got := e.balance(t, w.ID); got != 0 {
		t.Errorf("balance after reversal = %d, want 0", got)
	}
}

// P2-B02 测试先行：来源分类缺失的入账被拒（经账本，什么都不写）.
func TestLedgerRejectsMissingSourceClass(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	p := posting(w.ID, wallet.Credit, 10, "nosrc")
	p.Source = ""
	if _, err := e.l.Post(ctx, p); !errors.Is(err, wallet.ErrSourceMissing) {
		t.Errorf("posting without source: got %v, want ErrSourceMissing", err)
	}
	if entries, _ := e.l.Entries(ctx, w.ID); len(entries) != 0 || e.balance(t, w.ID) != 0 {
		t.Errorf("rejected posting left %d entries, balance %d", len(entries), e.balance(t, w.ID))
	}
}

// DEC-2026-151, AGENTS.md §4: GM and TEST sourced currency never lands in a
// non-test account's wallet, where it would mix with formal currency; test
// accounts take it, and their entries are test-marked in telemetry.
func TestTestSourcedCreditOnlyIntoTestAccounts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	live, test := e.open(t, liveChar), e.open(t, testChar)
	for _, src := range []wallet.SourceClass{wallet.SourceGM, wallet.SourceTest} {
		p := posting(live.ID, wallet.Credit, 10, "gm-live-"+string(src))
		p.Source = src
		if _, err := e.l.Post(ctx, p); !errors.Is(err, wallet.ErrTestSourceLive) {
			t.Errorf("%s credit into a live wallet: got %v, want ErrTestSourceLive", src, err)
		}
		p = posting(test.ID, wallet.Credit, 10, "gm-test-"+string(src))
		p.Source = src
		if _, err := e.l.Post(ctx, p); err != nil {
			t.Errorf("%s credit into a test account's wallet: %v", src, err)
		}
	}
	if got := e.balance(t, live.ID); got != 0 {
		t.Errorf("live wallet balance %d, want 0", got)
	}
	if entries, err := e.l.Entries(ctx, live.ID); err != nil || len(entries) != 0 {
		t.Errorf("live wallet entries after refused GM/TEST credits: %d (%v), want 0", len(entries), err)
	}
	evs := e.rec.events()
	if len(evs) != 2 || !evs[0].TestMarked || evs[0].Account != testAcct {
		t.Errorf("test account events = %+v", evs)
	}
}

// DEC-2026-166: a GM top-up of a formal account goes through COMPENSATION
// with a support ticket and an audit record, stored on the entry; one
// missing either is refused and changes neither balance nor entries. A GM
// sourced credit into the same formal wallet stays refused.
func TestCompensationCreditCarriesTicketAndAudit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	gm := posting(w.ID, wallet.Credit, 50, "gm-topup")
	gm.Source = wallet.SourceGM
	if _, err := e.l.Post(ctx, gm); !errors.Is(err, wallet.ErrTestSourceLive) {
		t.Errorf("GM credit into a formal wallet: got %v, want ErrTestSourceLive", err)
	}
	comp := posting(w.ID, wallet.Credit, 50, "comp-1")
	comp.Source = wallet.SourceCompensation
	for name, c := range map[string][2]string{"no ticket": {"", "audit-1"}, "no audit": {"T-1", ""}} {
		comp.TicketID, comp.AuditRef = c[0], c[1]
		if _, err := e.l.Post(ctx, comp); !errors.Is(err, wallet.ErrCompensationAudit) {
			t.Errorf("compensation %s: got %v, want ErrCompensationAudit", name, err)
		}
	}
	if entries, _ := e.l.Entries(ctx, w.ID); len(entries) != 0 || e.balance(t, w.ID) != 0 {
		t.Fatalf("refused credits left %d entries, balance %d", len(entries), e.balance(t, w.ID))
	}
	comp.TicketID, comp.AuditRef = "T-1", "audit-1"
	if _, err := e.l.Post(ctx, comp); err != nil {
		t.Fatalf("compensation with ticket and audit: %v", err)
	}
	entries, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(entries) != 1 || entries[0].TicketID != "T-1" || entries[0].AuditRef != "audit-1" ||
		e.balance(t, w.ID) != 50 {
		t.Errorf("compensation entry %+v (%v), balance %d", entries, err, e.balance(t, w.ID))
	}
}

// ISS-280③: a service fee is stored as SINK / SERVICE_FEE and read back;
// the database itself refuses a SINK row without a subclass (00025).
func TestSinkEntryStoresSubclass(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 100, "fund")); err != nil {
		t.Fatal(err)
	}
	fee := posting(w.ID, wallet.Debit, 30, "fee-1")
	fee.Source, fee.SinkSubclass = wallet.SourceSink, wallet.SinkServiceFee
	if _, err := e.l.Post(ctx, fee); err != nil {
		t.Fatalf("service fee: %v", err)
	}
	entries, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(entries) != 2 || entries[1].Source != wallet.SourceSink ||
		entries[1].SinkSubclass != wallet.SinkServiceFee || entries[0].SinkSubclass != "" {
		t.Errorf("entries %+v %v", entries, err)
	}
	_, err = e.f.Pool.Exec(ctx, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
		balance_before, balance_after, business_type, business_id, leg, source_class, request_id, root_event_id,
		config_hash, created_at) SELECT 999999, wallet_id, currency_id, 'DEBIT', 1, 70, 69, 'X', 'x', 'x', 'SINK',
		'x', 'x', 'h', created_at FROM wallet_entries WHERE entry_id = $1`, entries[1].ID)
	if err == nil {
		t.Error("SINK row without a subclass accepted by the database")
	}
}

// ISS-300① (00034): an NPC shop purchase is SINK / NPC_SHOP; its reversal
// is a SINK / NPC_SHOP credit referencing it. The database refuses a SINK
// credit that reverses nothing.
func TestShopSinkAndItsReversal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 100, "fund")); err != nil {
		t.Fatal(err)
	}
	buy := posting(w.ID, wallet.Debit, 30, "buy-1")
	buy.Source, buy.SinkSubclass = wallet.SourceSink, wallet.SinkNPCShop
	orig, err := e.l.Post(ctx, buy)
	if err != nil {
		t.Fatalf("shop purchase: %v", err)
	}
	rev, err := e.l.Reverse(ctx, wallet.Reversal{EntryID: orig[0].ID, Source: wallet.SourceSink, RequestID: "undo-1",
		RootEventID: "root-undo-1"})
	if err != nil {
		t.Fatalf("reversal: %v", err)
	}
	entries, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(entries) != 3 || entries[2].ID != rev.ID || entries[2].Source != wallet.SourceSink ||
		entries[2].SinkSubclass != wallet.SinkNPCShop || entries[2].Direction != wallet.Credit ||
		entries[2].ReversesEntryID != orig[0].ID || e.balance(t, w.ID) != 100 {
		t.Errorf("entries %+v %v", entries, err)
	}
	_, err = e.f.Pool.Exec(ctx, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
		balance_before, balance_after, business_type, business_id, leg, source_class, request_id, root_event_id,
		config_hash, created_at, sink_subclass) SELECT 999998, wallet_id, currency_id, 'CREDIT', 1, 100, 101, 'X', 'x',
		'x', 'SINK', 'x', 'x', 'h', created_at, 'NPC_SHOP' FROM wallet_entries WHERE entry_id = $1`, rev.ID)
	if err == nil {
		t.Error("SINK credit without a reversed entry accepted by the database")
	}
}

// ISS-306① (00037): a sale's proceeds are VENDOR_SALE with the sold
// instance's source class in origin_source_class; the buyback reverses
// them in the same class and origin. The database refuses a VENDOR_SALE
// entry without an origin, an origin on another class, and a VENDOR_SALE
// debit that reverses nothing.
func TestVendorSaleAndItsReversal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	sale := posting(w.ID, wallet.Credit, 30, "sale-1")
	sale.Source, sale.Origin = wallet.SourceVendorSale, "NATURAL"
	orig, err := e.l.Post(ctx, sale)
	if err != nil {
		t.Fatalf("vendor sale: %v", err)
	}
	rev, err := e.l.Reverse(ctx, wallet.Reversal{EntryID: orig[0].ID, Source: wallet.SourceVendorSale,
		RequestID: "bb-1", RootEventID: "root-bb-1"})
	if err != nil {
		t.Fatalf("reversal: %v", err)
	}
	entries, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(entries) != 2 || entries[0].Source != wallet.SourceVendorSale || entries[0].Origin != "NATURAL" ||
		entries[1].ID != rev.ID || entries[1].Source != wallet.SourceVendorSale || entries[1].Origin != "NATURAL" ||
		entries[1].Direction != wallet.Debit || entries[1].ReversesEntryID != orig[0].ID || e.balance(t, w.ID) != 0 {
		t.Errorf("entries %+v %v", entries, err)
	}
	insert := func(id int64, dir, source string, origin any) error {
		_, err := e.f.Pool.Exec(ctx, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
			balance_before, balance_after, business_type, business_id, leg, source_class, request_id, root_event_id,
			config_hash, created_at, origin_source_class) SELECT $2::bigint, wallet_id, currency_id, $3::text, 1, 1,
			1 + CASE $3::text WHEN 'CREDIT' THEN 1 ELSE -1 END, 'X', $6::text, 'x', $4::text, 'x', 'x', 'h', created_at,
			$5::text FROM wallet_entries WHERE entry_id = $1`, rev.ID, id, dir, source, origin, strconv.FormatInt(id, 10))
		if err != nil && !strings.Contains(err.Error(), "23514") {
			t.Errorf("entry %d: not a check violation: %v", id, err)
		}
		return err
	}
	if err := insert(999990, "CREDIT", "VENDOR_SALE", nil); err == nil {
		t.Error("VENDOR_SALE without origin accepted by the database")
	}
	if err := insert(999991, "CREDIT", "NATURAL", "NATURAL"); err == nil {
		t.Error("origin on a NATURAL entry accepted by the database")
	}
	if err := insert(999992, "DEBIT", "VENDOR_SALE", "NATURAL"); err == nil {
		t.Error("VENDOR_SALE debit without a reversed entry accepted by the database")
	}
	if err := insert(999993, "CREDIT", "VENDOR_SALE", "NATURAL"); err != nil {
		t.Errorf("VENDOR_SALE credit with origin refused: %v", err)
	}
}

func TestOpenCharacterWallet(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	a, b := e.open(t, liveChar), e.open(t, liveChar)
	if a.ID != b.ID || a.ID <= 0 {
		t.Errorf("opening twice gave %d and %d", a.ID, b.ID)
	}
	for cur, want := range map[string]error{"xuan_jade": wallet.ErrScopeMismatch, "gold": wallet.ErrUnknownCurrency} {
		err := pgx.BeginFunc(ctx, e.f.Pool, func(tx pgx.Tx) error {
			_, err := e.l.OpenCharacterWallet(ctx, walletdb.WithTx(tx), liveChar, cur)
			return err
		})
		if !errors.Is(err, want) {
			t.Errorf("open %s for a character: got %v, want %v", cur, err, want)
		}
	}
	if _, err := e.l.Wallet(ctx, 424242); !errors.Is(err, wallet.ErrWalletNotFound) {
		t.Errorf("missing wallet: got %v, want ErrWalletNotFound", err)
	}
}

// Multi-wallet postings lock in ascending wallet ID order whatever order the
// caller lists them in (05_technology/02 §2): crossing transfers never
// deadlock.
func TestCrossingTransfersDoNotDeadlock(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	a, b := e.open(t, liveChar), e.open(t, otherChar)
	for _, w := range []int64{a.ID, b.ID} {
		if _, err := e.l.Post(ctx, posting(w, wallet.Credit, 1000, fmt.Sprintf("seed-%d", w))); err != nil {
			t.Fatal(err)
		}
	}
	// 100 concurrent transactions against a small pool also catch a ledger
	// that reads through the pool while holding a transaction (pool
	// starvation); the deadline turns such a hang into a failure.
	tctx, cancel := context.WithTimeout(ctx, persisttest.Timeout)
	defer cancel()
	transfer := func(from, to int64, biz string) error {
		d, c := posting(from, wallet.Debit, 1, biz), posting(to, wallet.Credit, 1, biz)
		d.Source, c.Source = wallet.SourceSocial, wallet.SourceSocial
		_, err := e.l.Post(tctx, d, c)
		return err
	}
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := range 50 {
		wg.Go(func() { errs <- transfer(a.ID, b.ID, fmt.Sprintf("ab-%d", i)) })
		wg.Go(func() { errs <- transfer(b.ID, a.ID, fmt.Sprintf("ba-%d", i)) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("crossing transfer: %v", err)
		}
	}
	if ga, gb := e.balance(t, a.ID), e.balance(t, b.ID); ga != 1000 || gb != 1000 {
		t.Errorf("balances %d, %d; want 1000, 1000", ga, gb)
	}
}
