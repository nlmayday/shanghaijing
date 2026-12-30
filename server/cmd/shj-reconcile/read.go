package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReadInput is what one run reads: the flow window, the state's as-of time
// and the expiry grace.
type ReadInput struct {
	Window Window
	AsOf   time.Time
	Grace  time.Duration
}

// ReadInfo describes the transaction the run read in.
type ReadInfo struct {
	ReadOnly string    // SHOW transaction_read_only: "on"
	DBNow    time.Time // the transaction's now()
	// SoulsChecked is false: the store has no soul instance table yet
	// (items.kind is EQUIPMENT or STACK only; soul instances arrive with
	// P3-B01), so the soul red line has nothing to read.
	SoulsChecked bool
}

// itemsSQL: every instance with its ledger folded in. A split's new half
// starts with a SPLIT row from amount 0 (asset/instance stack.go).
var itemsSQL = `SELECT i.item_id, i.kind, i.template_id, i.source_class, i.location, i.root_event_id, i.amount,
		coalesce(i.container_id, 0), coalesce(i.location_ref_id, 0), coalesce(i.owner_character_id, 0),
		coalesce(i.owner_account_id, 0), i.test_marked, coalesce(a.is_test, false),
		coalesce(e.n, 0), coalesce(e.genesis, false), coalesce(e.net, 0)
	FROM items i ` + fmt.Sprintf(holderTestSQL, "i") + ` LEFT JOIN (
		SELECT item_id, count(*) AS n,
			bool_or(event_type = 'CREATED' OR (event_type = 'SPLIT' AND amount_before = 0)) AS genesis,
			sum(amount_after - amount_before)::bigint AS net
		FROM item_events GROUP BY item_id) e USING (item_id)
	ORDER BY i.item_id`

const walletsSQL = `SELECT w.wallet_id, w.currency_id, w.balance, coalesce(e.credits, 0), coalesce(e.debits, 0),
		coalesce(e.min_after, 0), coalesce(e.n, 0)
	FROM wallets w LEFT JOIN (
		SELECT wallet_id, count(*) AS n,
			coalesce(sum(amount) FILTER (WHERE direction = 'CREDIT'), 0)::bigint AS credits,
			coalesce(sum(amount) FILTER (WHERE direction = 'DEBIT'), 0)::bigint AS debits,
			least(min(balance_before), min(balance_after)) AS min_after
		FROM wallet_entries GROUP BY wallet_id) e USING (wallet_id)
	ORDER BY w.wallet_id`

const dropsSQL = `SELECT drop_id, item_id, state, expires_at FROM ground_drops
	WHERE state IN ('CREATED', 'PROTECTED', 'PUBLIC') ORDER BY drop_id`

const buybacksSQL = `SELECT buyback_entry_id, item_id, character_id, state, expires_at FROM buyback_entries
	WHERE state = 'BUYBACK_AVAILABLE' ORDER BY buyback_entry_id`

// claimsSQL: the claims instances point at, open or not.
const claimsSQL = `SELECT pending_claim_id, character_id, state FROM pending_claims
	WHERE pending_claim_id IN (SELECT location_ref_id FROM items WHERE location = 'PENDING_CLAIM')
	ORDER BY pending_claim_id`

// holderTestSQL joins an owner (character or account) to accounts.is_test.
const holderTestSQL = `LEFT JOIN characters c ON c.character_id = %[1]s.owner_character_id
	LEFT JOIN accounts a ON a.account_id = coalesce(%[1]s.owner_account_id, c.account_id)`

// outputSQL: pieces produced in the window (CREATED, MERGED_IN), by the
// instance's source class, current holder and whether the producing row is
// a wild kill settlement: business KILL_SETTLEMENT (asset/loot
// BusinessKill) of a committed kill_settlements row (ISS-396①).
var outputSQL = `SELECT i.source_class, i.kind, coalesce(a.is_test, false), i.test_marked,
		(e.business_type = 'KILL_SETTLEMENT' AND EXISTS (
			SELECT 1 FROM kill_settlements k WHERE k.death_event_id = e.business_id)) IS TRUE,
		count(*), sum(e.amount_after - e.amount_before)::bigint
	FROM item_events e JOIN items i USING (item_id) ` + fmt.Sprintf(holderTestSQL, "i") + `
	WHERE e.event_type IN ('CREATED', 'MERGED_IN') AND e.created_at >= $1 AND e.created_at < $2
	GROUP BY 1, 2, 3, 4, 5`

var walletFlowSQL = `SELECT e.currency_id, e.business_type, e.source_class, coalesce(e.sink_subclass, ''),
		coalesce(e.origin_source_class, ''), e.direction, e.reverses_entry_id IS NOT NULL, coalesce(a.is_test, false),
		count(*), sum(e.amount)::bigint
	FROM wallet_entries e JOIN wallets w ON w.wallet_id = e.wallet_id ` + fmt.Sprintf(holderTestSQL, "w") + `
	WHERE e.created_at >= $1 AND e.created_at < $2
	GROUP BY 1, 2, 3, 4, 5, 6, 7, 8`

const hashesSQL = `SELECT config_hash, count(*) FROM (
		SELECT config_hash FROM wallet_entries WHERE created_at >= $1 AND created_at < $2
		UNION ALL
		SELECT config_hash FROM item_events WHERE created_at >= $1 AND created_at < $2) h
	GROUP BY 1 ORDER BY 2 DESC, 1`

// capacitiesSQL: every character's bag and character warehouse with the
// realm node (no progress row is node 1, persist README §8.10.5) and the
// account's test flag.
const capacitiesSQL = `SELECT c.container_id, c.kind, c.owner_character_id, c.capacity, coalesce(p.realm_node, 1),
		a.is_test
	FROM containers c JOIN characters ch ON ch.character_id = c.owner_character_id
	JOIN accounts a ON a.account_id = ch.account_id
	LEFT JOIN character_progress p ON p.character_id = c.owner_character_id
	WHERE c.kind IN ('BAG', 'CHAR_WAREHOUSE') ORDER BY c.container_id`

// beginReadOnly opens the run's only transaction: REPEATABLE READ, so every
// query sees one snapshot, and READ ONLY, so PostgreSQL itself rejects any
// write (SQLSTATE 25006).
func beginReadOnly(ctx context.Context, pool *pgxpool.Pool) (pgx.Tx, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("reconcile: begin read-only transaction: %w", err)
	}
	return tx, nil
}

// Read reads the committed state and the window's flows in one read-only
// transaction, which it rolls back.
func Read(ctx context.Context, pool *pgxpool.Pool, in ReadInput) (State, Flows, ReadInfo, error) {
	tx, err := beginReadOnly(ctx, pool)
	if err != nil {
		return State{}, Flows{}, ReadInfo{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var info ReadInfo
	if err := tx.QueryRow(ctx, `SELECT current_setting('transaction_read_only'), now()`).Scan(&info.ReadOnly, &info.DBNow); err != nil {
		return State{}, Flows{}, info, fmt.Errorf("reconcile: transaction mode: %w", err)
	}
	st, err := readState(ctx, tx, in)
	if err != nil {
		return State{}, Flows{}, info, err
	}
	fl, err := readFlows(ctx, tx, in.Window)
	return st, fl, info, err
}

func readState(ctx context.Context, tx pgx.Tx, in ReadInput) (State, error) {
	st := State{AsOf: in.AsOf, Grace: in.Grace}
	var err error
	if st.Items, err = collect(ctx, tx, "items", itemsSQL, func(r pgx.Rows) (Item, error) {
		var it Item
		return it, r.Scan(&it.ID, &it.Kind, &it.Template, &it.Source, &it.Location, &it.RootEvent, &it.Amount,
			&it.ContainerID, &it.RefID, &it.OwnerChar, &it.OwnerAccount, &it.TestMarked, &it.OwnerTest, &it.Events,
			&it.Genesis, &it.LedgerNet)
	}); err != nil {
		return st, err
	}
	if st.Wallets, err = collect(ctx, tx, "wallets", walletsSQL, func(r pgx.Rows) (Wallet, error) {
		var w Wallet
		return w, r.Scan(&w.ID, &w.Currency, &w.Balance, &w.Credits, &w.Debits, &w.MinAfter, &w.Entries)
	}); err != nil {
		return st, err
	}
	if st.Drops, err = collect(ctx, tx, "ground drops", dropsSQL, func(r pgx.Rows) (Drop, error) {
		var d Drop
		return d, r.Scan(&d.ID, &d.ItemID, &d.State, &d.ExpiresAt)
	}); err != nil {
		return st, err
	}
	if st.Buybacks, err = collect(ctx, tx, "buybacks", buybacksSQL, func(r pgx.Rows) (Buyback, error) {
		var b Buyback
		return b, r.Scan(&b.ID, &b.ItemID, &b.CharacterID, &b.State, &b.ExpiresAt)
	}); err != nil {
		return st, err
	}
	if st.Claims, err = collect(ctx, tx, "pending claims", claimsSQL, func(r pgx.Rows) (Claim, error) {
		var c Claim
		return c, r.Scan(&c.ID, &c.CharacterID, &c.State)
	}); err != nil {
		return st, err
	}
	st.Capacities, err = collect(ctx, tx, "capacities", capacitiesSQL, func(r pgx.Rows) (Capacity, error) {
		var c Capacity
		return c, r.Scan(&c.ContainerID, &c.Kind, &c.CharacterID, &c.Capacity, &c.Node, &c.TestAccount)
	})
	return st, err
}

func readFlows(ctx context.Context, tx pgx.Tx, w Window) (Flows, error) {
	var fl Flows
	var err error
	if fl.Items, err = collect(ctx, tx, "item output", outputSQL, func(r pgx.Rows) (ItemOutput, error) {
		var o ItemOutput
		return o, r.Scan(&o.Source, &o.Kind, &o.TestAccount, &o.TestMarked, &o.KillRoot, &o.Events, &o.Pieces)
	}, w.Since, w.Until); err != nil {
		return fl, err
	}
	if fl.Wallet, err = collect(ctx, tx, "wallet flows", walletFlowSQL, func(r pgx.Rows) (WalletFlow, error) {
		var f WalletFlow
		return f, r.Scan(&f.Currency, &f.BusinessType, &f.Source, &f.SinkSubclass, &f.Origin, &f.Direction,
			&f.Reversal, &f.TestAccount, &f.Count, &f.Amount)
	}, w.Since, w.Until); err != nil {
		return fl, err
	}
	fl.ConfigHashes, err = collect(ctx, tx, "config hashes", hashesSQL, func(r pgx.Rows) (HashCount, error) {
		var h HashCount
		return h, r.Scan(&h.Hash, &h.Rows)
	}, w.Since, w.Until)
	return fl, err
}

// collect runs one query and scans every row.
func collect[T any](ctx context.Context, tx pgx.Tx, what, sql string, scan func(pgx.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("reconcile: %s: %w", what, err)
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("reconcile: %s row: %w", what, err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reconcile: %s: %w", what, err)
	}
	return out, nil
}
