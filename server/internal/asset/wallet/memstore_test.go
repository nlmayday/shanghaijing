package wallet

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"
)

// memStore is an in-memory Store for the offline ledger tests: one
// transaction at a time, rolled back on error, with the same unique and
// non-negative rules as migrations 00011 and 00012. The PostgreSQL store is
// tested against the dev database in persist/walletdb.
type memStore struct {
	mu       sync.Mutex
	wallets  map[int64]Wallet
	accounts map[int64]int64 // character → account
	entries  []Entry
	locks    []int64 // wallet IDs in lock order, across transactions
	failOn   string  // name of a Tx method that fails
	inTx     bool    // a transaction is open (it holds a pooled connection)
}

func newMemStore() *memStore {
	return &memStore{wallets: map[int64]Wallet{}, accounts: map[int64]int64{}}
}

type memTx struct{ m *memStore }

var errInjected = errorString("injected failure")

type errorString string

func (e errorString) Error() string { return string(e) }

func (m *memStore) InTx(_ context.Context, fn func(Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	wallets, entries := maps.Clone(m.wallets), slices.Clone(m.entries)
	m.inTx = true
	defer func() { m.inTx = false }()
	if err := fn(memTx{m}); err != nil {
		m.wallets, m.entries = wallets, entries
		return err
	}
	return nil
}

func (m *memStore) Wallet(_ context.Context, walletID int64) (Wallet, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.wallets[walletID]
	if !ok {
		return Wallet{}, ErrWalletNotFound
	}
	return w, nil
}

func (m *memStore) Entries(_ context.Context, walletID int64) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Entry
	for _, e := range m.entries {
		if e.WalletID == walletID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *memStore) WalletAccount(_ context.Context, walletID int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.wallets[walletID]
	if !ok {
		return 0, ErrWalletNotFound
	}
	if w.OwnerKind == OwnerCharacter {
		return m.accounts[w.OwnerID], nil
	}
	return w.OwnerID, nil
}

func (m *memStore) EntryWallet(_ context.Context, entryID int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if e.ID == entryID {
			return e.WalletID, nil
		}
	}
	return 0, ErrEntryNotFound
}

func (t memTx) LockWallet(_ context.Context, walletID int64) (Locked, error) {
	if t.m.failOn == "LockWallet" {
		return Locked{}, errInjected
	}
	w, ok := t.m.wallets[walletID]
	if !ok {
		return Locked{}, ErrWalletNotFound
	}
	t.m.locks = append(t.m.locks, walletID)
	acct := w.OwnerID
	if w.OwnerKind == OwnerCharacter {
		acct = t.m.accounts[w.OwnerID]
	}
	return Locked{Wallet: w, AccountID: acct}, nil
}

func (t memTx) EnsureCharacterWallet(_ context.Context, w Wallet, _ time.Time) (Wallet, error) {
	if t.m.failOn == "EnsureCharacterWallet" {
		return Wallet{}, errInjected
	}
	for _, have := range t.m.wallets {
		if have.OwnerKind == OwnerCharacter && have.OwnerID == w.OwnerID && have.Currency == w.Currency {
			return have, nil
		}
	}
	w.Balance, w.Version = 0, 0
	t.m.wallets[w.ID] = w
	return w, nil
}

func (t memTx) WriteEntry(_ context.Context, e Entry) error {
	if t.m.failOn == "WriteEntry" {
		return errInjected
	}
	for _, have := range t.m.entries {
		if have.BusinessType == e.BusinessType && have.BusinessID == e.BusinessID && have.Leg == e.Leg {
			return ErrDuplicateLeg
		}
		if e.ReversesEntryID != 0 && have.ReversesEntryID == e.ReversesEntryID {
			return ErrAlreadyReversed
		}
	}
	if e.BalanceAfter < 0 {
		return ErrInsufficientFunds
	}
	w := t.m.wallets[e.WalletID]
	w.Balance, w.Version = e.BalanceAfter, w.Version+1
	t.m.wallets[e.WalletID] = w
	t.m.entries = append(t.m.entries, e)
	return nil
}

func (t memTx) Entry(_ context.Context, entryID int64) (Entry, error) {
	for _, e := range t.m.entries {
		if e.ID == entryID {
			return e, nil
		}
	}
	return Entry{}, ErrEntryNotFound
}

func (t memTx) Reversed(_ context.Context, entryID int64) (bool, error) {
	if t.m.failOn == "Reversed" {
		return false, errInjected
	}
	for _, e := range t.m.entries {
		if e.ReversesEntryID == entryID {
			return true, nil
		}
	}
	return false, nil
}
