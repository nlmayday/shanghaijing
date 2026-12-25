package persist_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B15 schema (00046): one tutorial progress row per character and
// tutorial; the row is never deleted (the account's completion mark
// survives character deletion); the first completion, the skip and the
// delivery are written once; ACTIVE exactly when not finished; the
// version rises on every update. TUTORIAL_GRANT is a stored request
// operation.
func TestTutorialSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	put := func(char, acct int64, tutorial, state, finished string) error {
		return exec(t, f, `INSERT INTO tutorial_progress (character_id, tutorial_id, account_id, state, step, attempt,
			step_started_at, started_at, completed_at, finished_at, version, updated_at)
			VALUES ($1, $2, $3, $4, 1, 1, $5, $5, `+finished+`, `+finished+`, 1, $5)`, char, tutorial, acct, state, s03t0)
	}
	wantCode(t, "unknown character", put(999, acctA, "tut_forced", "ACTIVE", "NULL"), codeForeignKey)
	wantCode(t, "unknown state", put(charA, acctA, "tut_forced", "DONE", "NULL"), codeCheck)
	wantCode(t, "finished but active", put(charA, acctA, "tut_forced", "ACTIVE", "$5"), codeCheck)
	wantCode(t, "completed without completed_at", put(charA, acctA, "tut_forced", "COMPLETED", "NULL"), codeCheck)
	wantOK(t, "active row", put(charA, acctA, "tut_forced", "ACTIVE", "NULL"))
	wantCode(t, "a second row of the same tutorial", put(charA, acctA, "tut_forced", "ACTIVE", "NULL"), codeUnique)
	wantCode(t, "skipped without skipped_at", exec(t, f, `UPDATE tutorial_progress SET state = 'SKIPPED',
		finished_at = $1, version = 2 WHERE character_id = $2`, s03t0, charA), codeCheck)
	wantCode(t, "version not raised", exec(t, f, `UPDATE tutorial_progress SET step = 2 WHERE character_id = $1`, charA),
		codeRestrict)
	wantOK(t, "completed", exec(t, f, `UPDATE tutorial_progress SET state = 'COMPLETED', completed_at = $1,
		finished_at = $1, grant_request_id = 'g1', version = 2 WHERE character_id = $2`, s03t0, charA))
	wantCode(t, "first completion rewritten", exec(t, f, `UPDATE tutorial_progress SET completed_at = $1, version = 3
		WHERE character_id = $2`, s03t0.Add(time.Second), charA), codeRestrict)
	wantCode(t, "delivery rewritten", exec(t, f, `UPDATE tutorial_progress SET grant_request_id = 'g2', version = 3
		WHERE character_id = $1`, charA), codeRestrict)
	wantCode(t, "account changed", exec(t, f, `UPDATE tutorial_progress SET account_id = $1, version = 3
		WHERE character_id = $2`, acctB, charA), codeRestrict)
	wantOK(t, "replay keeps the first completion", exec(t, f, `UPDATE tutorial_progress SET state = 'ACTIVE',
		finished_at = NULL, replay = true, attempt = 2, step = 1, version = 3 WHERE character_id = $1`, charA))
	wantCode(t, "row deleted", exec(t, f, `DELETE FROM tutorial_progress WHERE character_id = $1`, charA), codeRestrict)
	for _, table := range []string{"asset_requests", "account_asset_requests"} {
		var def string
		if err := f.Pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, table+"_operation_check").Scan(&def); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(def, "'TUTORIAL_GRANT'") || !strings.Contains(def, "'HOTBAR_WRITE'") {
			t.Errorf("%s operations: %s", table, def)
		}
	}
}
