package persist_test

import (
	"context"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

const walletA = int64(501)

func seedWallet(t *testing.T, f *persisttest.Fixture, balance int64) {
	t.Helper()
	mustExec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, created_at, updated_at)
		VALUES ($1, $2, 'spirit_stone', $3, $4, $4)`, walletA, charA, balance, s03t0)
}

// P2-S03 completion standard: the database alone keeps balances
// non-negative (05_technology/02 §4 “任何币种不得因竞态变负”), even when two
// debits race past an application check.
func TestWalletBalanceNeverNegative(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantCode(t, "wallet created negative", exec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id,
		currency_id, balance, created_at, updated_at) VALUES (599, $1, 'x', -1, $2, $2)`, charA, s03t0), codeCheck)
	seedWallet(t, f, 100)
	wantCode(t, "debit below zero", exec(t, f, `UPDATE wallets SET balance = balance - 101 WHERE wallet_id = $1`, walletA), codeCheck)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = exec(t, f, `UPDATE wallets SET balance = balance - 60 WHERE wallet_id = $1`, walletA)
		}()
	}
	wg.Wait()
	failed := 0
	for _, err := range errs {
		if err != nil {
			wantCode(t, "racing debit", err, codeCheck)
			failed++
		}
	}
	var bal int64
	if err := f.Pool.QueryRow(t.Context(), `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA).Scan(&bal); err != nil {
		t.Fatal(err)
	}
	if failed != 1 || bal != 40 {
		t.Errorf("two racing debits of 60 from 100: %d failed, balance %d; want 1 failed, 40", failed, bal)
	}
	wantCode(t, "second wallet of the same currency", exec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id,
		currency_id, balance, created_at, updated_at) VALUES (502, $1, 'spirit_stone', 0, $2, $2)`, charA, s03t0), codeUnique)
	wantCode(t, "wallet with two owners", exec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, owner_account_id,
		currency_id, balance, created_at, updated_at) VALUES (503, $1, $2, 'jade', 0, $3, $3)`, charA, acctA, s03t0), codeCheck)
}

type entry struct {
	id             int64
	direction      string
	amount, before int64
	after          int64
	bizType, bizID string
	leg            string
	source         any
}

func insertEntry(t *testing.T, f *persisttest.Fixture, e entry) error {
	t.Helper()
	return exec(t, f, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
		balance_before, balance_after, business_type, business_id, leg, source_class, request_id, root_event_id,
		config_hash, created_at) VALUES ($1, $2, 'spirit_stone', $3, $4, $5, $6, $7, $8, $9, $10, 'req', 'root', 'h', $11)`,
		e.id, walletA, e.direction, e.amount, e.before, e.after, e.bizType, e.bizID, e.leg, e.source, s03t0)
}

// One entry per business_type + business_id + leg; entries are immutable;
// arithmetic and source class are enforced on every row.
func TestWalletEntryConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	seedWallet(t, f, 0)
	kill := entry{1, "CREDIT", 7, 0, 7, "KILL_SETTLEMENT", "death:1", "char:11", "NATURAL"}
	wantOK(t, "first entry", insertEntry(t, f, kill))
	dup := kill
	dup.id = 2
	wantCode(t, "same business_type + business_id + leg again", insertEntry(t, f, dup), codeUnique)
	other := kill
	other.id, other.leg, other.before, other.after = 3, "char:11:bonus", 7, 14
	wantOK(t, "same business, another leg", insertEntry(t, f, other))

	cases := map[string]entry{
		"negative balance after":  {4, "DEBIT", 20, 14, -6, "SHOP_BUY", "o:1", "buyer", "STORE"},
		"after ≠ before ± amount": {5, "CREDIT", 5, 14, 30, "SHOP_SELL", "o:2", "seller", "STORE"},
		"zero amount":             {6, "CREDIT", 0, 14, 14, "SHOP_SELL", "o:3", "seller", "STORE"},
		"missing source class":    {7, "CREDIT", 1, 14, 15, "SHOP_SELL", "o:4", "seller", nil},
		"unknown source class":    {8, "CREDIT", 1, 14, 15, "SHOP_SELL", "o:5", "seller", "LUCK"},
		"unknown direction":       {9, "SET", 1, 14, 15, "SHOP_SELL", "o:6", "seller", "STORE"},
	}
	for name, e := range cases {
		err := insertEntry(t, f, e)
		if e.source == nil {
			wantCode(t, name, err, "23502")
			continue
		}
		wantCode(t, name, err, codeCheck)
	}
	wantCode(t, "entries are not updated", exec(t, f, `UPDATE wallet_entries SET amount = 8 WHERE entry_id = 1`), codeRestrict)
	wantCode(t, "entries are not deleted", exec(t, f, `DELETE FROM wallet_entries WHERE entry_id = 1`), codeRestrict)
}

func insertResult(t *testing.T, f *persisttest.Fixture, req, sub, status string, code any) error {
	t.Helper()
	return exec(t, f, `INSERT INTO asset_requests (character_id, request_id, sub_key, operation, request_hash, status,
		error_code, result, root_event_id, config_hash, accepted_at, committed_at, retain_until)
		VALUES ($1, $2, $3, 'PICKUP', 'h', $4, $5, '\x00', 'root', 'cfg', $6, $6, $6::timestamptz + interval '1 day')`,
		charA, req, sub, status, code, s03t0)
}

// One stored result per request_id (per character; a pickup stores one per
// drop); only final results are stored, never UNKNOWN or FAILED_RETRYABLE.
func TestRequestIDHasOneResult(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "first result", insertResult(t, f, "r-1", "", "SUCCESS", nil))
	wantCode(t, "second result for the same request_id", insertResult(t, f, "r-1", "", "REJECTED", "BAG_FULL"), codeUnique)
	wantOK(t, "pickup: drop 1", insertResult(t, f, "r-2", "drop:1", "SUCCESS", nil))
	wantOK(t, "pickup: drop 2", insertResult(t, f, "r-2", "drop:2", "REJECTED", "LOOT_EXPIRED"))
	wantCode(t, "pickup: drop 1 again", insertResult(t, f, "r-2", "drop:1", "SUCCESS", nil), codeUnique)
	wantCode(t, "UNKNOWN is never stored", insertResult(t, f, "r-3", "", "UNKNOWN", "ASSET_TIMEOUT"), codeCheck)
	wantCode(t, "FAILED_RETRYABLE is never stored", insertResult(t, f, "r-4", "", "FAILED_RETRYABLE", "LOCK_TIMEOUT"), codeCheck)
	wantCode(t, "SUCCESS with an error code", insertResult(t, f, "r-5", "", "SUCCESS", "BAG_FULL"), codeCheck)
	wantCode(t, "REJECTED without an error code", insertResult(t, f, "r-6", "", "REJECTED", nil), codeCheck)
	wantCode(t, "empty request_id", insertResult(t, f, "", "", "SUCCESS", nil), codeCheck)
	wantCode(t, "stored results are not rewritten",
		exec(t, f, `UPDATE asset_requests SET status = 'REJECTED', error_code = 'X' WHERE request_id = 'r-1'`), codeRestrict)
}

func insertSettlement(t *testing.T, f *persisttest.Fixture, deathEvent string) error {
	t.Helper()
	return exec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node, seed_version,
		participants, qualification, owner_kind, owner_character_id, plan_hash, config_hash, killed_at, committed_at)
		VALUES ($1, 'qingqiu', 'm01', 1, 'v1', '[]', '[]', 'CHARACTER', $2, 'p', 'c', $3, $3)`, deathEvent, charA, s03t0)
}

// One settlement per death event (05_technology/02 §5; 10 §13.2): a replay
// of the same death cannot commit a second time.
func TestOneSettlementPerDeathEvent(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "first settlement", insertSettlement(t, f, "death:1"))
	wantCode(t, "same death event again", insertSettlement(t, f, "death:1"), codeUnique)
	wantOK(t, "another death event", insertSettlement(t, f, "death:2"))
	wantCode(t, "settlements are not rewritten",
		exec(t, f, `UPDATE kill_settlements SET plan_hash = 'q' WHERE death_event_id = 'death:1'`), codeRestrict)
	wantCode(t, "owner kind CHARACTER without character", exec(t, f, `INSERT INTO kill_settlements (death_event_id,
		map_id, monster_template_id, node, seed_version, participants, qualification, owner_kind, plan_hash, config_hash,
		killed_at, committed_at) VALUES ('death:3', 'qingqiu', 'm01', 1, 'v1', '[]', '[]', 'CHARACTER', 'p', 'c', $1, $1)`,
		s03t0), codeCheck)
}

// accounts.is_test (P2-B17, migration 00007): non-null, default false; the
// migration marks existing bot_ accounts and is safe to run again.
func TestAccountsIsTestBackfill(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	for i, login := range []string{"bot_0001", "alice", "robot_x"} {
		id := int64(i + 1)
		mustExec(t, f, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, id, s03t0)
		mustExec(t, f, `INSERT INTO account_credentials (credential_id, account_id, method, identifier, secret_hash,
			created_at, updated_at) VALUES ($1, $2, 'PASSWORD', $3, 'x', $4, $4)`, id+100, id, login, s03t0)
	}
	wantCode(t, "is_test is not null", exec(t, f, `UPDATE accounts SET is_test = NULL WHERE account_id = 1`), "23502")
	migs, err := persist.Embedded()
	if err != nil || len(migs) < 7 || migs[6].Name != "00007_accounts_is_test.sql" {
		t.Fatalf("migration 00007_accounts_is_test.sql missing: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	if _, err := f.Pool.Exec(ctx, migs[6].SQL); err != nil {
		t.Fatalf("running 00007 again: %v", err)
	}
	want := map[int64]bool{1: true, 2: false, 3: false}
	for id, w := range want {
		var got bool
		if err := f.Pool.QueryRow(ctx, `SELECT is_test FROM accounts WHERE account_id = $1`, id).Scan(&got); err != nil || got != w {
			t.Errorf("account %d is_test = %v (%v), want %v", id, got, err, w)
		}
	}
}
