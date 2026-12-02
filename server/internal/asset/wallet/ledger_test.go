package wallet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Offline tests of the ledger logic on memStore. The same behaviour is
// tested against PostgreSQL in persist/walletdb.

var lt0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

const (
	mLive, mTest     = int64(1), int64(2)
	mLiveCh, mTestCh = int64(11), int64(12)
	mOtherCh         = int64(13)
)

// mapTests answers the test flag like accountdb.Store.IsTestAccount, which
// reads through the connection pool. Calling it while a ledger transaction
// is open would wait for a second pooled connection while holding the
// first one and the wallet row lock: under load every connection ends up
// held by such a transaction and the pool deadlocks. The fake fails such
// calls.
type mapTests struct {
	flags map[int64]bool
	store *memStore
}

var errCalledInTx = errorString("IsTestAccount called inside a ledger transaction")

func (m mapTests) IsTestAccount(_ context.Context, a int64) (bool, error) {
	if m.store != nil && m.store.inTx {
		return false, errCalledInTx
	}
	if a == 99 {
		return false, errInjected
	}
	return m.flags[a], nil
}

type memEvents struct {
	evs  []telemetry.Event
	fail bool
}

func (m *memEvents) Emit(ev telemetry.Event) error {
	if m.fail {
		return errInjected
	}
	m.evs = append(m.evs, ev)
	return nil
}

type fixture struct {
	s   *memStore
	l   *Ledger
	ev  *memEvents
	log *bytes.Buffer
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	s := newMemStore()
	s.accounts = map[int64]int64{mLiveCh: mLive, mTestCh: mTest, mOtherCh: mLive}
	cur, err := CurrenciesFromRows([]map[string]any{
		{"id": "spirit_stone", "scope": "CHARACTER"}, {"id": "xuan_jade", "scope": "ACCOUNT"}})
	if err != nil {
		t.Fatal(err)
	}
	ev, buf := &memEvents{}, &bytes.Buffer{}
	l, err := NewLedger(Deps{Store: s, Clock: clock.NewFake(lt0), IDs: id.NewSequence(100), Currencies: cur,
		TestAccounts: mapTests{flags: map[int64]bool{mTest: true}, store: s}, Events: ev, Log: slog.New(slog.NewTextHandler(buf, nil))})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{s: s, l: l, ev: ev, log: buf}
}

func (f fixture) open(t *testing.T, char int64) Wallet {
	t.Helper()
	var w Wallet
	err := f.s.InTx(context.Background(), func(tx Tx) error {
		var err error
		w, err = f.l.OpenCharacterWallet(context.Background(), tx, char, "spirit_stone")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func mp(w int64, dir Direction, amount int64, biz string) Posting {
	return Posting{WalletID: w, Direction: dir, Amount: amount, BusinessType: "T", BusinessID: biz,
		Leg: fmt.Sprintf("w:%d", w), Counterparty: "npc", Source: SourceStore, RequestID: "r-" + biz,
		RootEventID: "root-" + biz, ConfigHash: "h", MapID: "qingqiu"}
}

func TestNewLedgerNeedsDependencies(t *testing.T) {
	if _, err := NewLedger(Deps{}); err == nil {
		t.Error("ledger without store accepted")
	}
	l, err := NewLedger(Deps{Store: newMemStore(), Clock: clock.NewFake(lt0), IDs: id.NewSequence(1),
		TestAccounts: mapTests{}})
	_ = l
	if err != nil || l.events == nil || l.log == nil {
		t.Errorf("defaults not filled: %v", err)
	}
}

func TestLedgerEntriesChainAndSum(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := f.open(t, mLiveCh)
	for i, p := range []Posting{mp(w.ID, Credit, 100, "a"), mp(w.ID, Debit, 30, "b"), mp(w.ID, Credit, 5, "c")} {
		got, err := f.l.Post(ctx, p)
		if err != nil || len(got) != 1 {
			t.Fatalf("post %d: %v", i, err)
		}
	}
	es, err := f.l.Entries(ctx, w.ID)
	if err != nil || len(es) != 3 {
		t.Fatalf("entries %d, %v", len(es), err)
	}
	var sum, prev int64
	for _, e := range es {
		if e.BalanceBefore != prev || e.BalanceAfter != prev+e.Signed() || !e.CreatedAt.Equal(lt0) {
			t.Errorf("entry %+v breaks the chain at %d", e, prev)
		}
		prev, sum = e.BalanceAfter, sum+e.Signed()
	}
	if got, _ := f.l.Wallet(ctx, w.ID); got.Balance != sum || sum != 75 || got.Version != 3 {
		t.Errorf("wallet %+v, entry sum %d; want 75 and version 3", got, sum)
	}
	if len(f.ev.evs) != 3 || f.ev.evs[1].Name != EventEntryPosted || f.ev.evs[1].Character != mLiveCh ||
		f.ev.evs[1].Account != mLive || f.ev.evs[1].TestMarked {
		t.Errorf("events = %+v", f.ev.evs)
	}
}

func TestLedgerRejectionsLeaveNoTrace(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := f.open(t, mLiveCh)
	if _, err := f.l.Post(ctx, mp(w.ID, Credit, 10, "a")); err != nil {
		t.Fatal(err)
	}
	gm := mp(w.ID, Credit, 10, "gm")
	gm.Source = SourceGM
	noSrc := mp(w.ID, Credit, 1, "x")
	noSrc.Source = ""
	cases := map[string]struct {
		ps   []Posting
		want error
	}{
		"duplicate leg":       {[]Posting{mp(w.ID, Credit, 3, "a")}, ErrDuplicateLeg},
		"insufficient":        {[]Posting{mp(w.ID, Debit, 11, "d")}, ErrInsufficientFunds},
		"second leg too much": {[]Posting{mp(w.ID, Debit, 6, "e1"), withLeg(mp(w.ID, Debit, 6, "e1"), "2")}, ErrInsufficientFunds},
		"gm into live":        {[]Posting{gm}, ErrTestSourceLive},
		"no source":           {[]Posting{noSrc}, ErrSourceMissing},
		"no postings":         {nil, ErrInvalidPosting},
		"missing wallet":      {[]Posting{mp(4242, Credit, 1, "m")}, ErrWalletNotFound},
	}
	for name, c := range cases {
		if _, err := f.l.Post(ctx, c.ps...); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	if got, _ := f.l.Wallet(ctx, w.ID); got.Balance != 10 {
		t.Errorf("balance after rejections = %d, want 10", got.Balance)
	}
	if es, _ := f.l.Entries(ctx, w.ID); len(es) != 1 || len(f.ev.evs) != 1 {
		t.Errorf("%d entries, %d events after rejections; want 1, 1", len(es), len(f.ev.evs))
	}
}

func withLeg(p Posting, leg string) Posting {
	p.Leg = leg
	return p
}

func TestLedgerTestAccountWallets(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := f.open(t, mTestCh)
	p := mp(w.ID, Credit, 10, "gm")
	p.Source = SourceTest
	if _, err := f.l.Post(ctx, p); err != nil {
		t.Fatal(err)
	}
	gmDebit := mp(w.ID, Debit, 4, "gm-take")
	gmDebit.Source = SourceGM
	if _, err := f.l.Post(ctx, gmDebit); err != nil {
		t.Errorf("GM debit: %v", err)
	}
	if len(f.ev.evs) != 2 || !f.ev.evs[0].TestMarked || f.ev.evs[0].Account != mTest {
		t.Errorf("events = %+v", f.ev.evs)
	}
	f.s.accounts[mOtherCh] = 99 // IsTestAccount fails for account 99
	o := f.open(t, mOtherCh)
	if _, err := f.l.Post(ctx, mp(o.ID, Credit, 1, "z")); !errors.Is(err, errInjected) {
		t.Errorf("test flag failure: got %v", err)
	}
}

func TestLedgerLocksInWalletIDOrder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a, b := f.open(t, mLiveCh), f.open(t, mOtherCh)
	if _, err := f.l.Post(ctx, mp(a.ID, Credit, 5, "s")); err != nil {
		t.Fatal(err)
	}
	f.s.locks = nil
	hi, lo := max(a.ID, b.ID), min(a.ID, b.ID)
	got, err := f.l.Post(ctx, mp(hi, Credit, 1, "t"), mp(lo, Credit, 1, "t"), mp(hi, Credit, 1, "u"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.s.locks, []int64{lo, hi}) {
		t.Errorf("lock order %v, want [%d %d], each once", f.s.locks, lo, hi)
	}
	if got[0].WalletID != hi || got[1].WalletID != lo || got[2].WalletID != hi {
		t.Errorf("results not in posting order: %d %d %d", got[0].WalletID, got[1].WalletID, got[2].WalletID)
	}
}

// PostIn and ReverseIn take the test marks resolved before the
// transaction; a wallet without one fails closed.
func TestPostInWithoutTestMarkFailsClosed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := f.open(t, mLiveCh)
	err := f.s.InTx(ctx, func(tx Tx) error {
		_, err := f.l.PostIn(ctx, tx, TestMarks{}, mp(w.ID, Credit, 1, "a"))
		return err
	})
	if !errors.Is(err, ErrMarksMissing) {
		t.Errorf("PostIn without marks: got %v, want ErrMarksMissing", err)
	}
	marks, err := f.l.TestMarks(ctx, w.ID, w.ID)
	if err != nil || len(marks) != 1 || marks[w.ID] {
		t.Fatalf("marks %v, %v", marks, err)
	}
	if _, err := f.l.TestMarks(ctx, 4242); !errors.Is(err, ErrWalletNotFound) {
		t.Errorf("marks of a missing wallet: %v", err)
	}
	if err := f.s.InTx(ctx, func(tx Tx) error {
		_, err := f.l.PostIn(ctx, tx, marks, mp(w.ID, Credit, 1, "b"))
		return err
	}); err != nil {
		t.Errorf("PostIn with marks: %v", err)
	}
}

func TestLedgerReversal(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := f.open(t, mLiveCh)
	debit := mp(w.ID, Debit, 4, "buy")
	if _, err := f.l.Post(ctx, mp(w.ID, Credit, 10, "fund")); err != nil {
		t.Fatal(err)
	}
	orig, err := f.l.Post(ctx, debit)
	if err != nil {
		t.Fatal(err)
	}
	r := Reversal{EntryID: orig[0].ID, Source: SourceCompensation, RequestID: "fix", RootEventID: "case"}
	if _, err := f.l.Reverse(ctx, r); !errors.Is(err, ErrCompensationAudit) {
		t.Errorf("compensation reversal without ticket and audit: got %v, want ErrCompensationAudit", err)
	}
	r.TicketID, r.AuditRef = "T-7", "audit-7"
	rev, err := f.l.Reverse(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	if rev.Direction != Credit || rev.Amount != 4 || rev.ReversesEntryID != orig[0].ID || rev.TicketID != "T-7" ||
		rev.AuditRef != "audit-7" || rev.BusinessType != BusinessReversal || rev.Leg != orig[0].Leg || rev.BalanceAfter != 10 {
		t.Errorf("reversal of a debit = %+v", rev.Entry)
	}
	if _, err := f.l.Reverse(ctx, r); !errors.Is(err, ErrAlreadyReversed) {
		t.Errorf("second reversal: %v", err)
	}
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: 1, Source: SourceGM, RequestID: "x", RootEventID: "x"}); !errors.Is(err, ErrEntryNotFound) {
		t.Errorf("missing entry: %v", err)
	}
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: orig[0].ID, RequestID: "y", RootEventID: "y"}); !errors.Is(err, ErrSourceMissing) {
		t.Errorf("reversal without source: %v", err)
	}
	f.s.failOn = "Reversed"
	fund, _ := f.l.Entries(ctx, w.ID)
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: fund[0].ID, Source: SourceGM, RequestID: "z", RootEventID: "z"}); !errors.Is(err, errInjected) {
		t.Errorf("Reversed failure: %v", err)
	}
	f.s.failOn = "LockWallet"
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: fund[0].ID, Source: SourceGM, RequestID: "z", RootEventID: "z"}); !errors.Is(err, errInjected) {
		t.Errorf("lock failure: %v", err)
	}
}

func TestLedgerOpenAndReads(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a, b := f.open(t, mLiveCh), f.open(t, mLiveCh)
	if a.ID != b.ID || a.OwnerKind != OwnerCharacter || a.OwnerID != mLiveCh {
		t.Errorf("open twice: %+v, %+v", a, b)
	}
	for cur, want := range map[string]error{"xuan_jade": ErrScopeMismatch, "gold": ErrUnknownCurrency} {
		err := f.s.InTx(ctx, func(tx Tx) error {
			_, err := f.l.OpenCharacterWallet(ctx, tx, mLiveCh, cur)
			return err
		})
		if !errors.Is(err, want) {
			t.Errorf("open %s: got %v, want %v", cur, err, want)
		}
	}
	f.s.failOn = "EnsureCharacterWallet"
	if err := f.s.InTx(ctx, func(tx Tx) error {
		_, err := f.l.OpenCharacterWallet(ctx, tx, mOtherCh, "spirit_stone")
		return err
	}); !errors.Is(err, errInjected) {
		t.Errorf("store failure on open: %v", err)
	}
	f.s.failOn = "WriteEntry"
	if _, err := f.l.Post(ctx, mp(a.ID, Credit, 1, "w")); !errors.Is(err, errInjected) {
		t.Errorf("store failure on write: %v", err)
	}
	if _, err := f.l.Wallet(ctx, 4242); !errors.Is(err, ErrWalletNotFound) {
		t.Errorf("missing wallet: %v", err)
	}
	if es, err := f.l.Entries(ctx, 4242); err != nil || len(es) != 0 {
		t.Errorf("entries of a missing wallet: %v %v", es, err)
	}
}

func TestAnnounceLogsRejectedEvents(t *testing.T) {
	f := newFixture(t)
	w := f.open(t, mLiveCh)
	f.ev.fail = true
	if _, err := f.l.Post(context.Background(), mp(w.ID, Credit, 1, "a")); err != nil {
		t.Fatalf("a rejected event must not fail the committed posting: %v", err)
	}
	if !strings.Contains(f.log.String(), "wallet.entry.posted not emitted") {
		t.Errorf("rejected event not logged: %q", f.log.String())
	}
}

func TestEntryEventForAccountWallet(t *testing.T) {
	ev := entryEvent(Posted{Entry: Entry{ID: 7, Direction: Debit, Amount: 3, Source: SourcePayment, CreatedAt: lt0},
		OwnerKind: OwnerAccount, OwnerID: 5, AccountID: 5})
	if ev.Character != 0 || ev.Account != 5 || ev.OccurredUnixMs != lt0.UnixMilli() || ev.Class != telemetry.ClassBusiness {
		t.Errorf("account wallet event = %+v", ev)
	}
}
