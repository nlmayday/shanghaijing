// Package walletdb is the PostgreSQL implementation of the wallet ledger's
// storage (wallet.Store, wallet.Tx) over wallets (00011) and wallet_entries
// (00012), server/internal/persist/README.md §8.7–§8.8 (P2-B02).
package walletdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
)

// Constraint names of migrations 00011 and 00012.
const (
	codeUnique       = "23505"
	codeCheck        = "23514"
	conLeg           = "wallet_entries_leg_uq"
	conReversal      = "wallet_entries_reversal_uq"
	conNonNegative   = "wallets_balance_non_negative"
	selectWalletCols = `SELECT wallet_id, owner_character_id, owner_account_id, currency_id, balance, version FROM wallets`
	selectEntryCols  = `SELECT entry_id, wallet_id, currency_id, direction, amount, balance_before, balance_after,
	business_type, business_id, leg, COALESCE(counterparty, ''), source_class, request_id, root_event_id,
	COALESCE(reverses_entry_id, 0), config_hash, COALESCE(ticket_id, ''), COALESCE(audit_ref, ''), COALESCE(sink_subclass, ''),
	COALESCE(origin_source_class, ''), created_at FROM wallet_entries`
)

// Store implements wallet.Store.
type Store struct{ pool *pgxpool.Pool }

var (
	_ wallet.Store = (*Store)(nil)
	_ wallet.Tx    = Tx{}
)

// New wraps a pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// InTx implements wallet.Store.
func (s *Store) InTx(ctx context.Context, fn func(wallet.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(Tx{tx: tx}) })
}

// Wallet implements wallet.Store.
func (s *Store) Wallet(ctx context.Context, walletID int64) (wallet.Wallet, error) {
	return scanWallet(s.pool.QueryRow(ctx, selectWalletCols+` WHERE wallet_id = $1`, walletID))
}

// Entries implements wallet.Store.
func (s *Store) Entries(ctx context.Context, walletID int64) ([]wallet.Entry, error) {
	rows, err := s.pool.Query(ctx, selectEntryCols+` WHERE wallet_id = $1 ORDER BY entry_id`, walletID)
	if err != nil {
		return nil, fmt.Errorf("walletdb: entries: %w", err)
	}
	defer rows.Close()
	var out []wallet.Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("walletdb: entries: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Rows is the read part of a pool or transaction (pgxpool.Pool, pgx.Tx).
type Rows interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// OwnedEntry is a ledger row with the character owning its wallet (0 for
// an account wallet).
type OwnedEntry struct {
	wallet.Entry
	Character int64
}

// BusinessEntries reads back the rows one business wrote (a settled
// death's, on replay; P2-C12b), in entry ID order, with each wallet's
// owning character.
func BusinessEntries(ctx context.Context, q Rows, businessType, businessID string) ([]OwnedEntry, error) {
	rows, err := q.Query(ctx, `SELECT e.entry_id, e.wallet_id, e.currency_id, e.direction, e.amount, e.balance_before,
		e.balance_after, e.business_type, e.business_id, e.leg, COALESCE(e.counterparty, ''), e.source_class, e.request_id,
		e.root_event_id, COALESCE(e.reverses_entry_id, 0), e.config_hash, COALESCE(e.ticket_id, ''), COALESCE(e.audit_ref, ''),
		COALESCE(e.sink_subclass, ''), COALESCE(e.origin_source_class, ''), e.created_at, COALESCE(w.owner_character_id, 0)
		FROM wallet_entries e JOIN wallets w ON w.wallet_id = e.wallet_id
		WHERE e.business_type = $1 AND e.business_id = $2 ORDER BY e.entry_id`, businessType, businessID)
	if err != nil {
		return nil, fmt.Errorf("walletdb: entries of %s/%s: %w", businessType, businessID, err)
	}
	defer rows.Close()
	var out []OwnedEntry
	for rows.Next() {
		var o OwnedEntry
		e := &o.Entry
		if err := rows.Scan(&e.ID, &e.WalletID, &e.Currency, &e.Direction, &e.Amount, &e.BalanceBefore, &e.BalanceAfter,
			&e.BusinessType, &e.BusinessID, &e.Leg, &e.Counterparty, &e.Source, &e.RequestID, &e.RootEventID,
			&e.ReversesEntryID, &e.ConfigHash, &e.TicketID, &e.AuditRef, &e.SinkSubclass, &e.Origin, &e.CreatedAt,
			&o.Character); err != nil {
			return nil, fmt.Errorf("walletdb: entries of %s/%s: %w", businessType, businessID, err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("walletdb: entries of %s/%s: %w", businessType, businessID, err)
	}
	return out, nil
}

// WalletAccount implements wallet.Store.
func (s *Store) WalletAccount(ctx context.Context, walletID int64) (int64, error) {
	var acct int64
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(w.owner_account_id, c.account_id)
		FROM wallets w LEFT JOIN characters c ON c.character_id = w.owner_character_id
		WHERE w.wallet_id = $1`, walletID).Scan(&acct)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, wallet.ErrWalletNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("walletdb: wallet owner: %w", err)
	}
	return acct, nil
}

// EntryWallet implements wallet.Store.
func (s *Store) EntryWallet(ctx context.Context, entryID int64) (int64, error) {
	var w int64
	err := s.pool.QueryRow(ctx, `SELECT wallet_id FROM wallet_entries WHERE entry_id = $1`, entryID).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, wallet.ErrEntryNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("walletdb: entry wallet: %w", err)
	}
	return w, nil
}

// Querier is the part of an open transaction the ledger uses (pgx.Tx, or
// the asset command executor's transaction, asset/tx.Querier).
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Tx implements wallet.Tx over an open transaction. WithTx lets an asset
// command post wallet entries in the same transaction as its other
// changes (05_technology/02 §1: one asset command, one transaction).
type Tx struct{ tx Querier }

// WithTx wraps an open transaction.
func WithTx(tx Querier) Tx { return Tx{tx: tx} }

// LockWallet implements wallet.Tx.
func (t Tx) LockWallet(ctx context.Context, walletID int64) (wallet.Locked, error) {
	row := t.tx.QueryRow(ctx, `SELECT w.wallet_id, w.owner_character_id, w.owner_account_id, w.currency_id,
		w.balance, w.version, COALESCE(w.owner_account_id, c.account_id)
		FROM wallets w LEFT JOIN characters c ON c.character_id = w.owner_character_id
		WHERE w.wallet_id = $1 FOR UPDATE OF w`, walletID)
	var lk wallet.Locked
	var char, acct *int64
	err := row.Scan(&lk.ID, &char, &acct, &lk.Currency, &lk.Balance, &lk.Version, &lk.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet.Locked{}, wallet.ErrWalletNotFound
	}
	if err != nil {
		return wallet.Locked{}, fmt.Errorf("walletdb: lock: %w", err)
	}
	lk.OwnerKind, lk.OwnerID = ownerOf(char, acct)
	return lk, nil
}

// EnsureCharacterWallet implements wallet.Tx.
func (t Tx) EnsureCharacterWallet(ctx context.Context, w wallet.Wallet, at time.Time) (wallet.Wallet, error) {
	if _, err := t.tx.Exec(ctx, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance,
		created_at, updated_at) VALUES ($1, $2, $3, 0, $4, $4)
		ON CONFLICT (owner_character_id, currency_id) WHERE owner_character_id IS NOT NULL DO NOTHING`,
		w.ID, w.OwnerID, w.Currency, at); err != nil {
		return wallet.Wallet{}, fmt.Errorf("walletdb: create wallet: %w", err)
	}
	return scanWallet(t.tx.QueryRow(ctx, selectWalletCols+` WHERE owner_character_id = $1 AND currency_id = $2`,
		w.OwnerID, w.Currency))
}

// writeEntrySQL appends the entry and sets the balance it explains in one
// statement (one round trip, P2-B02). The UPDATE reads the inserted row, so
// the balance moves only with its entry; a constraint violation of either
// part fails the whole statement and changes nothing.
const writeEntrySQL = `WITH entry AS (
		INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
		balance_before, balance_after, business_type, business_id, leg, counterparty, source_class, request_id,
		root_event_id, reverses_entry_id, config_hash, created_at, ticket_id, audit_ref, sink_subclass,
		origin_source_class)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
		RETURNING wallet_id, balance_after, created_at)
	UPDATE wallets w SET balance = entry.balance_after, version = w.version + 1, updated_at = entry.created_at
	FROM entry WHERE w.wallet_id = entry.wallet_id`

// WriteEntry implements wallet.Tx: the entry and the balance it explains
// are written together, in one statement.
func (t Tx) WriteEntry(ctx context.Context, e wallet.Entry) error {
	var reverses *int64
	if e.ReversesEntryID != 0 {
		reverses = &e.ReversesEntryID
	}
	tag, err := t.tx.Exec(ctx, writeEntrySQL,
		e.ID, e.WalletID, e.Currency, string(e.Direction), e.Amount, e.BalanceBefore, e.BalanceAfter,
		e.BusinessType, e.BusinessID, e.Leg, nullable(e.Counterparty), string(e.Source), e.RequestID, e.RootEventID,
		reverses, e.ConfigHash, e.CreatedAt, nullable(e.TicketID), nullable(e.AuditRef),
		nullable(string(e.SinkSubclass)), nullable(e.Origin))
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("walletdb: entry %d: wallet %d balance not updated", e.ID, e.WalletID)
	}
	return nil
}

// Entry implements wallet.Tx.
func (t Tx) Entry(ctx context.Context, entryID int64) (wallet.Entry, error) {
	e, err := scanEntry(t.tx.QueryRow(ctx, selectEntryCols+` WHERE entry_id = $1`, entryID))
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet.Entry{}, wallet.ErrEntryNotFound
	}
	if err != nil {
		return wallet.Entry{}, fmt.Errorf("walletdb: entry: %w", err)
	}
	return e, nil
}

// Reversed implements wallet.Tx.
func (t Tx) Reversed(ctx context.Context, entryID int64) (bool, error) {
	var done bool
	if err := t.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM wallet_entries WHERE reverses_entry_id = $1)`,
		entryID).Scan(&done); err != nil {
		return false, fmt.Errorf("walletdb: reversed: %w", err)
	}
	return done, nil
}

func scanWallet(row pgx.Row) (wallet.Wallet, error) {
	var w wallet.Wallet
	var char, acct *int64
	if err := row.Scan(&w.ID, &char, &acct, &w.Currency, &w.Balance, &w.Version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return wallet.Wallet{}, wallet.ErrWalletNotFound
		}
		return wallet.Wallet{}, fmt.Errorf("walletdb: read wallet: %w", err)
	}
	w.OwnerKind, w.OwnerID = ownerOf(char, acct)
	return w, nil
}

func scanEntry(row pgx.Row) (wallet.Entry, error) {
	var e wallet.Entry
	err := row.Scan(&e.ID, &e.WalletID, &e.Currency, &e.Direction, &e.Amount, &e.BalanceBefore, &e.BalanceAfter,
		&e.BusinessType, &e.BusinessID, &e.Leg, &e.Counterparty, &e.Source, &e.RequestID, &e.RootEventID,
		&e.ReversesEntryID, &e.ConfigHash, &e.TicketID, &e.AuditRef, &e.SinkSubclass, &e.Origin, &e.CreatedAt)
	return e, err
}

// nullable stores an empty string as NULL.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ownerOf(char, acct *int64) (wallet.OwnerKind, int64) {
	if char != nil {
		return wallet.OwnerCharacter, *char
	}
	if acct != nil {
		return wallet.OwnerAccount, *acct
	}
	return "", 0
}

// mapError turns the ledger's constraint violations into wallet errors.
func mapError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.Code == codeUnique && pg.ConstraintName == conLeg:
			return wallet.ErrDuplicateLeg
		case pg.Code == codeUnique && pg.ConstraintName == conReversal:
			return wallet.ErrAlreadyReversed
		case pg.Code == codeCheck && pg.ConstraintName == conNonNegative:
			return wallet.ErrInsufficientFunds
		}
	}
	return fmt.Errorf("walletdb: %w", err)
}
