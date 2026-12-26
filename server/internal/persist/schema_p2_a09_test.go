package persist_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-A09 schema (00053): one manual and bar per character with the switch
// record (first trial used, the realm whose free switch is used, the
// absolute end of the cooldown); the version rises on every update; the
// row is never deleted. The manual switch fee is a SINK entry of subclass
// MANUAL_SWITCH.
func TestCharacterSkillLoadoutsSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	put := func(char, version int64, manual, bar string) error {
		return exec(t, f, `INSERT INTO character_skill_loadouts (character_id, manual_id, skill_bar, version, updated_at)
			VALUES ($1, $2, $3::text[], $4, $5)`, char, manual, bar, version, s03t0)
	}
	wantCode(t, "unknown character", put(999, 1, "qmj_sha", "{}"), codeForeignKey)
	wantCode(t, "version 0", put(charA, 0, "qmj_sha", "{}"), codeCheck)
	wantCode(t, "empty manual", put(charA, 1, "", "{}"), codeCheck)
	wantCode(t, "null slot", put(charA, 1, "qmj_sha", "{qmj_a1,NULL}"), codeCheck)
	wantCode(t, "two-dimensional", put(charA, 1, "qmj_sha", "{{a,b},{c,d}}"), codeCheck)
	wantOK(t, "bar with an empty slot", put(charA, 1, "qmj_sha", "{qmj_a1,\"\",qmj_a3}"))
	wantCode(t, "second row of one character", put(charA, 2, "qmj_sha", "{}"), codeUnique)
	wantCode(t, "version not raised", exec(t, f, `UPDATE character_skill_loadouts SET manual_id = 'qmj_qing'
		WHERE character_id = $1`, charA), codeRestrict)
	wantOK(t, "switched with cooldown", exec(t, f, `UPDATE character_skill_loadouts SET manual_id = 'qmj_qing', version = 2,
		trial_used = true, free_switch_realm = 'lianqi', switch_cooldown_until = $2 WHERE character_id = $1`, charA, s03t0))
	wantCode(t, "moved to another character", exec(t, f, `UPDATE character_skill_loadouts SET character_id = $2, version = 3
		WHERE character_id = $1`, charA, charB), codeRestrict)
	wantCode(t, "deleted", exec(t, f, `DELETE FROM character_skill_loadouts WHERE character_id = $1`, charA), codeRestrict)
	var def string
	if err := f.Pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conname = 'wallet_entries_sink_subclass_check' AND connamespace = current_schema()::regnamespace`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"'SERVICE_FEE'", "'NPC_SHOP'", "'MANUAL_SWITCH'"} {
		if !strings.Contains(def, want) {
			t.Errorf("sink subclasses %s lack %s", def, want)
		}
	}
}
