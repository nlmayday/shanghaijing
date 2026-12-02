package persist_test

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

func insertAccountResult(t *testing.T, f *persisttest.Fixture, acct int64, req, sub, status string, code any) error {
	t.Helper()
	return exec(t, f, `INSERT INTO account_asset_requests (account_id, request_id, sub_key, operation, request_hash,
		status, error_code, result, root_event_id, config_hash, accepted_at, committed_at, retain_until)
		VALUES ($1, $2, $3, 'SETTINGS_WRITE', 'h', $4, $5, '\x00', 'root', 'cfg', $6, $6, $6::timestamptz + interval '1 day')`,
		acct, req, sub, status, code, s03t0)
}

// P2-B03, DEC-2026-163①: request_id is unique per initiator. Account-level
// commands keep their results under (account_id, request_id); the same
// string from another account, or from a character of the same account,
// does not collide. Same final-result-only and no-rewrite rules as the
// character table.
func TestAccountRequestIDHasOneResult(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "first account result", insertAccountResult(t, f, acctA, "r-1", "", "SUCCESS", nil))
	wantCode(t, "same account, same request_id", insertAccountResult(t, f, acctA, "r-1", "", "REJECTED", "X"), codeUnique)
	wantOK(t, "other account, same request_id", insertAccountResult(t, f, acctB, "r-1", "", "SUCCESS", nil))
	wantOK(t, "character of the same account, same request_id", insertResult(t, f, "r-1", "", "SUCCESS", nil))
	wantCode(t, "unknown account", insertAccountResult(t, f, 999, "r-2", "", "SUCCESS", nil), codeForeignKey)
	wantCode(t, "UNKNOWN is never stored", insertAccountResult(t, f, acctA, "r-3", "", "UNKNOWN", "X"), codeCheck)
	wantCode(t, "FAILED_RETRYABLE is never stored",
		insertAccountResult(t, f, acctA, "r-4", "", "FAILED_RETRYABLE", "X"), codeCheck)
	wantCode(t, "SUCCESS with an error code", insertAccountResult(t, f, acctA, "r-5", "", "SUCCESS", "X"), codeCheck)
	wantCode(t, "REJECTED without an error code", insertAccountResult(t, f, acctA, "r-6", "", "REJECTED", nil), codeCheck)
	wantCode(t, "empty request_id", insertAccountResult(t, f, acctA, "", "", "SUCCESS", nil), codeCheck)
	wantCode(t, "stored account results are not rewritten",
		exec(t, f, `UPDATE account_asset_requests SET status = 'REJECTED', error_code = 'X' WHERE request_id = 'r-1'`),
		codeRestrict)
	wantOK(t, "expired results may be deleted", exec(t, f, `DELETE FROM account_asset_requests WHERE account_id = $1`, acctB))
}

// DEC-2026-166: a COMPENSATION entry carries its ticket and its audit
// record; the database refuses one missing either.
func TestCompensationEntryNeedsTicketAndAudit(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, created_at, updated_at)
		VALUES (900, $1, 'spirit_stone', $2, $2)`, charA, s03t0)
	entry := func(id int64, src string, ticket, audit any) error {
		return exec(t, f, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
			balance_before, balance_after, business_type, business_id, leg, source_class, request_id, root_event_id,
			config_hash, created_at, ticket_id, audit_ref)
			VALUES ($1, 900, 'spirit_stone', 'CREDIT', 1, 0, 1, 'B', $6, 'l', $2, 'r', 'root', 'cfg', $3, $4, $5)`,
			id, src, s03t0, ticket, audit, fmt.Sprintf("b-%d", id))
	}
	wantCode(t, "COMPENSATION without ticket", entry(1, "COMPENSATION", nil, "audit-1"), codeCheck)
	wantCode(t, "COMPENSATION without audit", entry(2, "COMPENSATION", "T-1", nil), codeCheck)
	wantCode(t, "COMPENSATION with blank ticket", entry(3, "COMPENSATION", "", "audit-1"), codeCheck)
	wantOK(t, "COMPENSATION with ticket and audit", entry(4, "COMPENSATION", "T-1", "audit-1"))
	wantOK(t, "other sources need neither", entry(5, "STORE", nil, nil))
}
