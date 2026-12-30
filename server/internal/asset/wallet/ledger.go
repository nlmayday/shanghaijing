package wallet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// TestAccounts reads the account-level test flag. It is implemented by
// persist/accountdb.Store.IsTestAccount (P2-B17), the only reader of
// accounts.is_test. That reads through the connection pool, so the ledger
// calls it only before a transaction (TestMarks), never while one holds a
// connection and wallet row locks: otherwise concurrent postings exhaust
// the pool and deadlock.
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Deps are the Ledger's collaborators.
type Deps struct {
	Store        Store
	Clock        clock.Clock
	IDs          id.Generator
	Currencies   Currencies
	TestAccounts TestAccounts
	Events       telemetry.Emitter // nil: telemetry.Nop
	Log          *slog.Logger      // nil: slog.Default()
}

// Ledger posts wallet entries. Each posting is one entry plus the new
// balance, written in the caller's transaction under the wallet's row lock.
type Ledger struct {
	store  Store
	clock  clock.Clock
	ids    id.Generator
	cur    Currencies
	tests  TestAccounts
	events telemetry.Emitter
	log    *slog.Logger
}

// NewLedger checks the dependencies.
func NewLedger(d Deps) (*Ledger, error) {
	if d.Store == nil || d.Clock == nil || d.IDs == nil || d.TestAccounts == nil {
		return nil, errors.New("wallet: NewLedger needs Store, Clock, IDs and TestAccounts")
	}
	if d.Events == nil {
		d.Events = telemetry.Nop{}
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Ledger{store: d.Store, clock: d.Clock, ids: d.IDs, cur: d.Currencies, tests: d.TestAccounts,
		events: d.Events, log: d.Log}, nil
}

// Posted is a committed entry with what the event needs about its wallet.
type Posted struct {
	Entry
	OwnerKind OwnerKind
	OwnerID   int64
	AccountID int64 // the owning account (the character's account for character wallets)
	OwnerTest bool  // the owning account is a test account
	MapID     string
}

// Reversal reverses one committed entry with a new entry of the opposite
// direction that references it (05_technology/02 §4). The reversal of a
// SINK entry has Source SINK and keeps the original's subclass (ISS-300①).
type Reversal struct {
	EntryID     int64
	Source      SourceClass
	RequestID   string
	RootEventID string
	ConfigHash  string
	// TicketID and AuditRef: required when Source is COMPENSATION.
	TicketID string
	AuditRef string
}

// OpenCharacterWallet returns the character's wallet of a CHARACTER-scope
// currency, creating it with balance 0 inside tx when missing. There is no
// opener for ACCOUNT-scope currencies in this phase: the xuan jade table
// shape exists, its entry point does not (P2-B02).
func (l *Ledger) OpenCharacterWallet(ctx context.Context, tx Tx, characterID int64, currency string) (Wallet, error) {
	scope, ok := l.cur.Scope(currency)
	if !ok {
		return Wallet{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, currency)
	}
	if scope != OwnerCharacter {
		return Wallet{}, fmt.Errorf("%w: %q is %s scope", ErrScopeMismatch, currency, scope)
	}
	w := Wallet{ID: int64(l.ids.Next()), OwnerKind: OwnerCharacter, OwnerID: characterID, Currency: currency}
	got, err := tx.EnsureCharacterWallet(ctx, w, l.clock.Now())
	if err != nil {
		return Wallet{}, fmt.Errorf("wallet: open character %d %s: %w", characterID, currency, err)
	}
	return got, nil
}

// TestMarks tells, for each wallet, whether its owning account is a test
// account. Call it before opening the transaction that posts to those
// wallets and pass the result to PostIn or ReverseIn. A wallet's owner
// never changes; an is_test flip racing a posting is settled by the value
// read here.
func (l *Ledger) TestMarks(ctx context.Context, walletIDs ...int64) (TestMarks, error) {
	if bt, ok := l.tests.(WalletOwnerTests); ok {
		return batchedMarks(ctx, bt, walletIDs)
	}
	marks := make(TestMarks, len(walletIDs))
	byAccount := map[int64]bool{}
	for _, w := range walletIDs {
		if _, done := marks[w]; done {
			continue
		}
		acct, err := l.store.WalletAccount(ctx, w)
		if err != nil {
			return nil, fmt.Errorf("wallet %d: owner: %w", w, err)
		}
		test, ok := byAccount[acct]
		if !ok {
			if test, err = l.tests.IsTestAccount(ctx, acct); err != nil {
				return nil, fmt.Errorf("wallet %d: test flag of account %d: %w", w, acct, err)
			}
			byAccount[acct] = test
		}
		marks[w] = test
	}
	return marks, nil
}

// WalletOwnerTests is an optional capability of TestAccounts (implemented
// by persist/accountdb.Store): the test marks of several wallets' owning
// accounts in one read, so a posting resolves its marks in one round trip
// (P2-B02). Wallets that do not exist are absent from the result. Like
// IsTestAccount it reads through the pool: call it only before a
// transaction.
type WalletOwnerTests interface {
	WalletOwnerTests(ctx context.Context, walletIDs []int64) (map[int64]bool, error)
}

func batchedMarks(ctx context.Context, bt WalletOwnerTests, walletIDs []int64) (TestMarks, error) {
	uniq := make([]int64, 0, len(walletIDs))
	seen := make(map[int64]bool, len(walletIDs))
	for _, w := range walletIDs {
		if !seen[w] {
			seen[w] = true
			uniq = append(uniq, w)
		}
	}
	got, err := bt.WalletOwnerTests(ctx, uniq)
	if err != nil {
		return nil, fmt.Errorf("wallet: test marks of %v: %w", uniq, err)
	}
	marks := make(TestMarks, len(uniq))
	for _, w := range uniq {
		test, ok := got[w]
		if !ok {
			return nil, fmt.Errorf("wallet %d: owner: %w", w, ErrWalletNotFound)
		}
		marks[w] = test
	}
	return marks, nil
}

// TestMarks maps wallet IDs to whether the owning account is a test
// account (DEC-2026-151).
type TestMarks map[int64]bool

// Post resolves the test marks, runs PostIn in its own transaction and
// announces the entries after the commit.
func (l *Ledger) Post(ctx context.Context, ps ...Posting) ([]Posted, error) {
	if err := validateAll(ps); err != nil {
		return nil, err
	}
	ids := make([]int64, len(ps))
	for i, p := range ps {
		ids[i] = p.WalletID
	}
	marks, err := l.TestMarks(ctx, ids...)
	if err != nil {
		return nil, err
	}
	var out []Posted
	err = l.store.InTx(ctx, func(tx Tx) error {
		var err error
		out, err = l.PostIn(ctx, tx, marks, ps...)
		return err
	})
	if err != nil {
		return nil, err
	}
	l.Announce(out)
	return out, nil
}

// Reverse resolves the test mark, runs ReverseIn in its own transaction and
// announces the entry.
func (l *Ledger) Reverse(ctx context.Context, r Reversal) (Posted, error) {
	w, err := l.store.EntryWallet(ctx, r.EntryID)
	if err != nil {
		return Posted{}, fmt.Errorf("wallet: reverse %d: %w", r.EntryID, err)
	}
	marks, err := l.TestMarks(ctx, w)
	if err != nil {
		return Posted{}, err
	}
	var out Posted
	err = l.store.InTx(ctx, func(tx Tx) error {
		var err error
		out, err = l.ReverseIn(ctx, tx, marks, r)
		return err
	})
	if err != nil {
		return Posted{}, err
	}
	l.Announce([]Posted{out})
	return out, nil
}

// Wallet reads one wallet.
func (l *Ledger) Wallet(ctx context.Context, walletID int64) (Wallet, error) {
	w, err := l.store.Wallet(ctx, walletID)
	if err != nil {
		return Wallet{}, fmt.Errorf("wallet %d: %w", walletID, err)
	}
	return w, nil
}

// Entries returns a wallet's entries in entry order (P2-D12 reconciles the
// balance against their sum).
func (l *Ledger) Entries(ctx context.Context, walletID int64) ([]Entry, error) {
	es, err := l.store.Entries(ctx, walletID)
	if err != nil {
		return nil, fmt.Errorf("wallet %d: entries: %w", walletID, err)
	}
	return es, nil
}
