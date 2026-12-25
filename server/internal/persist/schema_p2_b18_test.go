package persist_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B18 schema (00051): an account records the registration agreement
// version it accepted and when; both are set together or both are empty
// (accounts made before 00051 and bot accounts); the version is positive.
func TestAccountAgreementSchema(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	put := func(id int64, version, at any) error {
		return exec(t, f, `INSERT INTO accounts (account_id, agreement_version, agreement_accepted_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)`, id, version, at, s03t0)
	}
	wantOK(t, "accepted", put(1, 1, s03t0))
	wantOK(t, "none (old or bot account)", put(2, nil, nil))
	wantCode(t, "version without time", put(3, 1, nil), codeCheck)
	wantCode(t, "time without version", put(4, nil, s03t0), codeCheck)
	wantCode(t, "version 0", put(5, 0, s03t0), codeCheck)
}

// P2-B18 schema (00052): GM announcements. Title and body are not empty;
// expiry is after the start; the version starts at 1 and rises on every
// update; a withdrawn announcement stays withdrawn and is never changed
// again; rows are never deleted (08_operations/02 §11: sent history is
// kept).
func TestAnnouncementsSchema(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	later := s03t0.Add(3600e9)
	put := func(id int64, title, body string, expires any, version int) error {
		return exec(t, f, `INSERT INTO announcements (announcement_id, title, body, priority, starts_at, expires_at, version,
			created_by, updated_by, created_at, updated_at) VALUES ($1, $2, $3, 5, $4, $5, $6, 'gm', 'gm', $4, $4)`,
			id, title, body, s03t0, expires, version)
	}
	wantOK(t, "row", put(1, "维护", "今晚维护", later, 1))
	wantOK(t, "no expiry", put(2, "t", "b", nil, 1))
	wantCode(t, "same id", put(1, "t", "b", nil, 1), codeUnique)
	wantCode(t, "empty title", put(3, "", "b", nil, 1), codeCheck)
	wantCode(t, "empty body", put(4, "t", "", nil, 1), codeCheck)
	wantCode(t, "expiry not after start", put(5, "t", "b", s03t0, 1), codeCheck)
	wantCode(t, "version 0", put(6, "t", "b", nil, 0), codeCheck)
	wantCode(t, "negative priority", exec(t, f, `INSERT INTO announcements (announcement_id, title, body, priority, starts_at,
		version, created_by, updated_by, created_at, updated_at) VALUES (7, 't', 'b', -1, $1, 1, 'gm', 'gm', $1, $1)`, s03t0), codeCheck)
	wantCode(t, "version not raised", exec(t, f, `UPDATE announcements SET title = 'x' WHERE announcement_id = 1`), codeRestrict)
	wantOK(t, "edit", exec(t, f, `UPDATE announcements SET title = 'x', version = 2 WHERE announcement_id = 1`))
	wantOK(t, "withdraw", exec(t, f, `UPDATE announcements SET withdrawn_at = $1, version = 3 WHERE announcement_id = 1`, later))
	wantCode(t, "edit after withdraw", exec(t, f, `UPDATE announcements SET title = 'y', version = 4
		WHERE announcement_id = 1`), codeRestrict)
	wantCode(t, "un-withdraw", exec(t, f, `UPDATE announcements SET withdrawn_at = NULL, version = 4
		WHERE announcement_id = 1`), codeRestrict)
	wantCode(t, "delete", exec(t, f, `DELETE FROM announcements WHERE announcement_id = 2`), codeRestrict)
}
