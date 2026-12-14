package wallet

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
)

// BusinessReversal is the business_type of reversal entries; their
// business_id is the reversed entry's ID and their leg the reversed leg.
const BusinessReversal = "REVERSAL"

// held is a wallet locked by the current transaction.
type held struct {
	Locked
	test bool
}

// PostIn applies the postings inside tx: wallets are locked in ascending
// wallet ID order whatever order the postings come in (05_technology/02 §2),
// funds are checked under the lock, and each posting writes its entry and
// the new balance. marks comes from TestMarks, resolved before tx opened.
// The result is in the postings' order. The caller commits and then calls
// Announce; on any error the caller rolls back.
func (l *Ledger) PostIn(ctx context.Context, tx Tx, marks TestMarks, ps ...Posting) ([]Posted, error) {
	if err := validateAll(ps); err != nil {
		return nil, err
	}
	order := make([]int, len(ps))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(ps[a].WalletID, ps[b].WalletID) })
	locks := map[int64]*held{}
	out := make([]Posted, len(ps))
	for _, i := range order {
		h, err := l.hold(ctx, tx, marks, locks, ps[i].WalletID)
		if err != nil {
			return nil, err
		}
		if out[i], err = l.write(ctx, tx, h, ps[i], 0); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func validateAll(ps []Posting) error {
	if len(ps) == 0 {
		return fmt.Errorf("%w: no postings", ErrInvalidPosting)
	}
	for _, p := range ps {
		if err := p.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// ReverseIn writes the reversal of one entry inside tx: a new entry of the
// opposite direction and the same amount that references the original. The
// original is never changed; an entry is reversed at most once. marks must
// cover the entry's wallet (TestMarks before tx opened).
func (l *Ledger) ReverseIn(ctx context.Context, tx Tx, marks TestMarks, r Reversal) (Posted, error) {
	orig, err := tx.Entry(ctx, r.EntryID)
	if err != nil {
		return Posted{}, fmt.Errorf("wallet: reverse %d: %w", r.EntryID, err)
	}
	p := Posting{WalletID: orig.WalletID, Direction: Credit, Amount: orig.Amount, BusinessType: BusinessReversal,
		BusinessID: strconv.FormatInt(orig.ID, 10), Leg: orig.Leg, Counterparty: orig.Counterparty,
		Source: r.Source, RequestID: r.RequestID, RootEventID: r.RootEventID, ConfigHash: r.ConfigHash,
		TicketID: r.TicketID, AuditRef: r.AuditRef}
	if orig.Direction == Credit {
		p.Direction = Debit
	}
	// A SINK entry is reversed in its own class and subclass, and only a SINK
	// entry may be reversed as SINK (ISS-300①): the money returns from the
	// sink, it is no new output.
	if (r.Source == SourceSink) != (orig.Source == SourceSink) {
		return Posted{}, fmt.Errorf("%w: entry %d is %s, reversal %s", ErrSinkClass, orig.ID, orig.Source, r.Source)
	}
	if r.Source == SourceSink {
		p.SinkSubclass = orig.SinkSubclass
	}
	// A sale to an NPC is reversed (bought back) in its own class with the
	// sold instance's origin, and only a sale is reversed as VENDOR_SALE
	// (ISS-306①).
	if (r.Source == SourceVendorSale) != (orig.Source == SourceVendorSale) {
		return Posted{}, fmt.Errorf("%w: entry %d is %s, reversal %s", ErrVendorSaleClass, orig.ID, orig.Source, r.Source)
	}
	if r.Source == SourceVendorSale {
		p.Origin = orig.Origin
	}
	if err := p.validate(true); err != nil {
		return Posted{}, err
	}
	h, err := l.hold(ctx, tx, marks, map[int64]*held{}, p.WalletID)
	if err != nil {
		return Posted{}, err
	}
	done, err := tx.Reversed(ctx, orig.ID)
	if err != nil {
		return Posted{}, fmt.Errorf("wallet: reverse %d: %w", orig.ID, err)
	}
	if done {
		return Posted{}, fmt.Errorf("%w: %d", ErrAlreadyReversed, orig.ID)
	}
	return l.write(ctx, tx, h, p, orig.ID)
}

// hold locks a wallet once per transaction. Its owner's test mark comes
// from marks; a wallet missing from marks fails closed.
func (l *Ledger) hold(ctx context.Context, tx Tx, marks TestMarks, locks map[int64]*held, walletID int64) (*held, error) {
	if h, ok := locks[walletID]; ok {
		return h, nil
	}
	test, ok := marks[walletID]
	if !ok {
		return nil, fmt.Errorf("%w: wallet %d", ErrMarksMissing, walletID)
	}
	lk, err := tx.LockWallet(ctx, walletID)
	if err != nil {
		return nil, fmt.Errorf("wallet: lock %d: %w", walletID, err)
	}
	h := &held{Locked: lk, test: test}
	locks[walletID] = h
	return h, nil
}

// write checks one posting against the held wallet and writes its entry
// with the new balance.
func (l *Ledger) write(ctx context.Context, tx Tx, h *held, p Posting, reverses int64) (Posted, error) {
	if p.Direction == Credit && p.Source.TestMarked() && !h.test {
		return Posted{}, fmt.Errorf("%w: wallet %d, source %s", ErrTestSourceLive, h.ID, p.Source)
	}
	after, err := p.apply(h.Balance)
	if err != nil {
		return Posted{}, fmt.Errorf("wallet %d: %w", h.ID, err)
	}
	e := Entry{ID: int64(l.ids.Next()), WalletID: h.ID, Currency: h.Currency, Direction: p.Direction,
		Amount: p.Amount, BalanceBefore: h.Balance, BalanceAfter: after, BusinessType: p.BusinessType,
		BusinessID: p.BusinessID, Leg: p.Leg, Counterparty: p.Counterparty, Source: p.Source,
		RequestID: p.RequestID, RootEventID: p.RootEventID, ReversesEntryID: reverses, ConfigHash: p.ConfigHash,
		TicketID: p.TicketID, AuditRef: p.AuditRef, SinkSubclass: p.SinkSubclass, Origin: p.Origin, CreatedAt: l.clock.Now()}
	if err := tx.WriteEntry(ctx, e); err != nil {
		return Posted{}, fmt.Errorf("wallet %d: entry %s/%s/%s: %w", h.ID, p.BusinessType, p.BusinessID, p.Leg, err)
	}
	h.Balance, h.Version = after, h.Version+1
	return Posted{Entry: e, OwnerKind: h.OwnerKind, OwnerID: h.OwnerID, AccountID: h.AccountID,
		OwnerTest: h.test, MapID: p.MapID}, nil
}
