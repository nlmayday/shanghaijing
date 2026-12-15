package persist_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B16 schema (00039; README §8.10.17, §8.10.18): a character in its
// recycle period keeps its slot (DEC-2026-159⑦), one pending deletion per
// character, the deletion's purge time is absolute and after the request,
// one request id per account; settings hold scalar JSON values per account
// key under the account's settings header.
func TestCharacterDeletionConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	purge := s03t0.AddDate(0, 0, 7)
	newChar := func(id int64, slot int, name string) error {
		return exec(t, f, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, $2, $3, 'qmj', $4, '{}', $4, $5, $5)`, id, acctA, slot, name, s03t0)
	}
	mustExec(t, f, `UPDATE characters SET lifecycle = 'PENDING_DELETE', delete_requested_at = $2, purge_at = $3
		WHERE character_id = $1`, charA, s03t0, purge)
	wantCode(t, "a new character in a recycling character's slot", newChar(21, 0, "丙"), codeUnique)
	ins := func(id int64, char int64, req string, at, purgeAt any) error {
		return exec(t, f, `INSERT INTO character_deletions (deletion_id, account_id, character_id, request_id, requested_at,
			purge_at) VALUES ($1, $2, $3, $4, $5, $6)`, id, acctA, char, req, at, purgeAt)
	}
	wantCode(t, "purge before the request", ins(1, charA, "d1", s03t0, s03t0), codeCheck)
	wantCode(t, "empty request id", ins(2, charA, "", s03t0, purge), codeCheck)
	wantOK(t, "deletion", ins(3, charA, "d1", s03t0, purge))
	wantCode(t, "second pending deletion of one character", ins(4, charA, "d2", s03t0, purge), codeUnique)
	wantOK(t, "another character of the account", newChar(22, 1, "丁"))
	wantCode(t, "request id reused in the account", ins(5, 22, "d1", s03t0, purge), codeUnique)
	resolve := func(outcome string, restoreReq, at any) error {
		return exec(t, f, `UPDATE character_deletions SET outcome = $2, restore_request_id = $3, resolved_at = $4
			WHERE deletion_id = $1`, int64(3), outcome, restoreReq, at)
	}
	wantCode(t, "resolved without a time", resolve("RESTORED", "r1", nil), codeCheck)
	wantCode(t, "restored without its request", resolve("RESTORED", nil, s03t0), codeCheck)
	wantCode(t, "purged with a restore request", resolve("PURGED", "r1", purge), codeCheck)
	wantCode(t, "unknown outcome", resolve("GONE", nil, purge), codeCheck)
	wantOK(t, "purged", resolve("PURGED", nil, purge))
	mustExec(t, f, `UPDATE characters SET lifecycle = 'PURGED' WHERE character_id = $1`, charA)
	wantOK(t, "a purged character frees its slot", newChar(23, 0, "戊"))
}

func TestSettingsConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	put := func(key, value string) error {
		return exec(t, f, `INSERT INTO settings (account_id, key, value, schema_version, updated_at)
			VALUES ($1, $2, $3::jsonb, 1, $4)`, acctA, key, value, s03t0)
	}
	wantCode(t, "a setting without the account header", put("auto_attack", "true"), codeForeignKey)
	header := func(version, schema int64) error {
		return exec(t, f, `INSERT INTO account_settings (account_id, version, schema_version, updated_at)
			VALUES ($1, $2, $3, $4)`, acctA, version, schema, s03t0)
	}
	wantCode(t, "version 0", header(0, 1), codeCheck)
	wantCode(t, "schema version 0", header(1, 0), codeCheck)
	wantOK(t, "header", header(1, 1))
	wantOK(t, "bool", put("auto_attack", "true"))
	wantOK(t, "string", put("auto_pickup_min_quality", `"fan"`))
	wantOK(t, "int", put("flash", "40"))
	wantCode(t, "object value", put("nested", `{"a": 1}`), codeCheck)
	wantCode(t, "null value", put("nothing", "null"), codeCheck)
	wantCode(t, "bad key", put("Bad Key", "true"), codeCheck)
	wantCode(t, "same key twice", put("auto_attack", "false"), codeUnique)
}

// The hotbar layout is one row per character (总指挥 2026-12-15): a
// version, a structure version and the slots as a JSON array.
func TestHotbarConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	put := func(char, version, schema int64, slots string) error {
		return exec(t, f, `INSERT INTO character_hotbars (character_id, version, schema_version, slots, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, $5)`, char, version, schema, slots, s03t0)
	}
	wantCode(t, "unknown character", put(999, 1, 1, "[]"), codeForeignKey)
	wantCode(t, "version 0", put(charA, 0, 1, "[]"), codeCheck)
	wantCode(t, "schema version 0", put(charA, 1, 0, "[]"), codeCheck)
	wantCode(t, "slots not an array", put(charA, 1, 1, `{"a": 1}`), codeCheck)
	wantOK(t, "layout", put(charA, 1, 1, `[{"bar": 0, "slot": 0, "skill_id": "qmj_s01"}]`))
	wantCode(t, "two layouts of one character", put(charA, 2, 1, "[]"), codeUnique)
	// HOTBAR_WRITE (AssetOperation 32) is a stored request operation.
	for _, table := range []string{"asset_requests", "account_asset_requests"} {
		var def string
		if err := f.Pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, table+"_operation_check").Scan(&def); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(def, "'HOTBAR_WRITE'") || !strings.Contains(def, "'STARTER_GRANT'") {
			t.Errorf("%s operations: %s", table, def)
		}
	}
}
