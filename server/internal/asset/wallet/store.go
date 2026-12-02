package wallet

import (
	"context"
	"time"
)

// Store is the ledger's storage, implemented over PostgreSQL by
// persist/walletdb (tables wallets 00011, wallet_entries 00012).
type Store interface {
	// InTx runs fn in one database transaction: committed when fn returns
	// nil, rolled back otherwise.
	InTx(ctx context.Context, fn func(Tx) error) error
	// Wallet reads one wallet; ErrWalletNotFound when missing.
	Wallet(ctx context.Context, walletID int64) (Wallet, error)
	// Entries returns a wallet's entries in entry ID order.
	Entries(ctx context.Context, walletID int64) ([]Entry, error)
	// WalletAccount returns the account owning a wallet (the character's
	// account for character wallets); ErrWalletNotFound when missing.
	WalletAccount(ctx context.Context, walletID int64) (int64, error)
	// EntryWallet returns the wallet of an entry; ErrEntryNotFound when
	// missing.
	EntryWallet(ctx context.Context, entryID int64) (int64, error)
}

// Tx is the work the ledger does inside one transaction. There is no
// operation that sets a balance on its own: the balance only moves with
// WriteEntry, together with the entry that explains it.
type Tx interface {
	// LockWallet takes the wallet's row lock for the rest of the
	// transaction and returns it with its owning account (the character's
	// account for character wallets); ErrWalletNotFound when missing.
	LockWallet(ctx context.Context, walletID int64) (Locked, error)
	// EnsureCharacterWallet inserts w (balance 0) unless the character
	// already has a wallet of that currency, and returns the stored wallet.
	EnsureCharacterWallet(ctx context.Context, w Wallet, at time.Time) (Wallet, error)
	// WriteEntry appends e and sets the wallet's balance to e.BalanceAfter.
	// It returns ErrDuplicateLeg or ErrAlreadyReversed for the unique
	// constraints, ErrInsufficientFunds for the non-negative balance check.
	WriteEntry(ctx context.Context, e Entry) error
	// Entry reads one entry; ErrEntryNotFound when missing.
	Entry(ctx context.Context, entryID int64) (Entry, error)
	// Reversed reports whether an entry already has a reversal.
	Reversed(ctx context.Context, entryID int64) (bool, error)
}

// Locked is a wallet under the current transaction's row lock.
type Locked struct {
	Wallet
	AccountID int64
}
