package persist_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B13c schema (00047): one pin order per character, only quest
// instance IDs in order; no empty or repeated entry; the version rises on
// every update; the row is never deleted (an empty list clears the pins).
// QUEST_PIN_SET is a stored request operation.
func TestQuestPinsSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	put := func(char, version int64, ids string) error {
		return exec(t, f, `INSERT INTO quest_pins (character_id, quest_instance_ids, version, updated_at)
			VALUES ($1, $2::bigint[], $3, $4)`, char, ids, version, s03t0)
	}
	wantCode(t, "unknown character", put(999, 1, "{}"), codeForeignKey)
	wantCode(t, "version 0", put(charA, 0, "{}"), codeCheck)
	wantCode(t, "null entry", put(charA, 1, "{1,NULL}"), codeCheck)
	wantCode(t, "repeated entry", put(charA, 1, "{1,2,1}"), codeCheck)
	wantCode(t, "two-dimensional", put(charA, 1, "{{1,2},{3,4}}"), codeCheck)
	wantOK(t, "order", put(charA, 1, "{3,1,2}"))
	wantCode(t, "second row of one character", put(charA, 2, "{}"), codeUnique)
	wantCode(t, "version not raised", exec(t, f, `UPDATE quest_pins SET quest_instance_ids = '{1}'
		WHERE character_id = $1`, charA), codeRestrict)
	wantCode(t, "repeated on update", exec(t, f, `UPDATE quest_pins SET quest_instance_ids = '{1,1}', version = 2
		WHERE character_id = $1`, charA), codeCheck)
	wantOK(t, "cleared", exec(t, f, `UPDATE quest_pins SET quest_instance_ids = '{}', version = 2
		WHERE character_id = $1`, charA))
	wantCode(t, "deleted", exec(t, f, `DELETE FROM quest_pins WHERE character_id = $1`, charA), codeRestrict)
	for _, table := range []string{"asset_requests", "account_asset_requests"} {
		var def string
		if err := f.Pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, table+"_operation_check").Scan(&def); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(def, "'QUEST_PIN_SET'") || !strings.Contains(def, "'TUTORIAL_GRANT'") {
			t.Errorf("%s operations: %s", table, def)
		}
	}
}
