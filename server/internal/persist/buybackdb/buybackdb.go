// Package buybackdb is the SQL of NPC sales and the 24-hour buyback
// (P2-B11): buyback_entries (00035, server/internal/persist/README.md
// §8.10.10) and the equipment facts a sale judges. Every function runs on
// a querier the caller gives — an asset command's transaction, the expiry
// sweep's transaction, or the pool for the read-only views. It never
// begins or commits.
package buybackdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is a transaction or the pool.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Entry states (05_technology/02 §8; SOLD_TO_NPC lives only inside the
// sale transaction) and close reasons.
const (
	StateAvailable  = "BUYBACK_AVAILABLE"
	StateBoughtBack = "BOUGHT_BACK"
	StateSalvaged   = "EXPIRED_SALVAGED"

	ReasonBoughtBack = "BOUGHT_BACK"
	ReasonExpired    = "EXPIRED"
	ReasonEvicted    = "EVICTED"
)

// Entry is one buyback_entries row.
type Entry struct {
	ID, Character, Item, Seq int64
	Price, Liability         int64
	Currency                 string
	State                    string
	SaleRequestID            string
	SaleWalletEntry          int64 // 0: a free sale without a wallet entry
	SoldAt, ExpiresAt        time.Time
}

// Live reports whether the entry can still be bought back at now.
func (e Entry) Live(now time.Time) bool { return e.State == StateAvailable && now.Before(e.ExpiresAt) }

const entryCols = `buyback_entry_id, character_id, item_id, fifo_seq, price, liability_settled, currency_id, state,
	sale_request_id, coalesce(sale_wallet_entry_id, 0), sold_at, expires_at`

func scanEntry(row pgx.Row) (Entry, error) {
	var e Entry
	err := row.Scan(&e.ID, &e.Character, &e.Item, &e.Seq, &e.Price, &e.Liability, &e.Currency, &e.State,
		&e.SaleRequestID, &e.SaleWalletEntry, &e.SoldAt, &e.ExpiresAt)
	return e, err
}

func nz(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// NextSeq is the character's next FIFO sequence.
func NextSeq(ctx context.Context, q Querier, character int64) (int64, error) {
	var n int64
	if err := q.QueryRow(ctx, `SELECT coalesce(max(fifo_seq), 0) + 1 FROM buyback_entries WHERE character_id = $1`,
		character).Scan(&n); err != nil {
		return 0, fmt.Errorf("buybackdb: next sequence of %d: %w", character, err)
	}
	return n, nil
}

// Insert writes a BUYBACK_AVAILABLE entry.
func Insert(ctx context.Context, q Querier, e Entry) error {
	if _, err := q.Exec(ctx, `INSERT INTO buyback_entries (buyback_entry_id, character_id, item_id, fifo_seq, state,
		price, liability_settled, currency_id, sale_request_id, sale_wallet_entry_id, sold_at, expires_at)
		VALUES ($1, $2, $3, $4, 'BUYBACK_AVAILABLE', $5, $6, $7, $8, $9, $10, $11)`,
		e.ID, e.Character, e.Item, e.Seq, e.Price, e.Liability, e.Currency, e.SaleRequestID, nz(e.SaleWalletEntry),
		e.SoldAt, e.ExpiresAt); err != nil {
		return fmt.Errorf("buybackdb: insert entry %d: %w", e.ID, err)
	}
	return nil
}

func collect(rows pgx.Rows, err error) ([]Entry, error) {
	if err != nil {
		return nil, fmt.Errorf("buybackdb: %w", err)
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("buybackdb: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LiveEntries lists the character's entries still buyable at now, oldest
// first; forUpdate locks them (a sale counting and evicting).
func LiveEntries(ctx context.Context, q Querier, character int64, now time.Time, forUpdate bool) ([]Entry, error) {
	sql := `SELECT ` + entryCols + ` FROM buyback_entries WHERE character_id = $1 AND state = 'BUYBACK_AVAILABLE'
		AND expires_at > $2 ORDER BY fifo_seq`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	return collect(q.Query(ctx, sql, character, now))
}

// LockEntry returns the character's entry under a row lock; false when the
// character has no such entry.
func LockEntry(ctx context.Context, q Querier, character, id int64) (Entry, bool, error) {
	e, err := scanEntry(q.QueryRow(ctx, `SELECT `+entryCols+` FROM buyback_entries WHERE buyback_entry_id = $1
		AND character_id = $2 FOR UPDATE`, id, character))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("buybackdb: lock entry %d: %w", id, err)
	}
	return e, true, nil
}

// LockAny returns any entry under a row lock (the expiry sweep).
func LockAny(ctx context.Context, q Querier, id int64) (Entry, bool, error) {
	e, err := scanEntry(q.QueryRow(ctx, `SELECT `+entryCols+` FROM buyback_entries WHERE buyback_entry_id = $1
		FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("buybackdb: lock entry %d: %w", id, err)
	}
	return e, true, nil
}

// Close moves an available entry to its terminal state; buybackRequest is
// the buyback command's request ID (BOUGHT_BACK only).
func Close(ctx context.Context, q Querier, id int64, state, reason, buybackRequest string, now time.Time) error {
	var req any
	if buybackRequest != "" {
		req = buybackRequest
	}
	tag, err := q.Exec(ctx, `UPDATE buyback_entries SET state = $2, close_reason = $3, buyback_request_id = $4,
		closed_at = $5 WHERE buyback_entry_id = $1 AND state = 'BUYBACK_AVAILABLE'`, id, state, reason, req, now)
	if err != nil {
		return fmt.Errorf("buybackdb: close entry %d: %w", id, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("buybackdb: entry %d is not available", id)
	}
	return nil
}

// Due lists up to limit available entries whose expiry is at or before
// now, oldest expiry first.
func Due(ctx context.Context, q Querier, now time.Time, limit int) ([]int64, error) {
	rows, err := q.Query(ctx, `SELECT buyback_entry_id FROM buyback_entries WHERE state = 'BUYBACK_AVAILABLE'
		AND expires_at <= $1 ORDER BY expires_at, buyback_entry_id LIMIT $2`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("buybackdb: due entries: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("buybackdb: due entries: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Facts are the equipment inputs a sale judges (equipment_instances):
// grade, aptitude band, set and unique IDs, enhancement and reforge, the
// tutorial mark and the vendor liability accrued at generation (00031).
type Facts struct {
	Quality, Band, SetID, UniqueID string
	Enhance                        int
	Reforged                       bool
	Entitlement                    bool
	Liability                      int64
}

// SaleFacts reads the facts of the equipment instances among ids; stacks
// have none.
func SaleFacts(ctx context.Context, q Querier, ids []int64) (map[int64]Facts, error) {
	out := make(map[int64]Facts, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `SELECT item_id, quality_id, aptitude_band_id, coalesce(set_id, ''), coalesce(unique_id, ''),
		enhance_level, reforge_count > 0, progression_entitlement, vendor_liability
		FROM equipment_instances WHERE item_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("buybackdb: sale facts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var f Facts
		if err := rows.Scan(&id, &f.Quality, &f.Band, &f.SetID, &f.UniqueID, &f.Enhance, &f.Reforged, &f.Entitlement,
			&f.Liability); err != nil {
			return nil, fmt.Errorf("buybackdb: sale facts: %w", err)
		}
		out[id] = f
	}
	return out, rows.Err()
}
