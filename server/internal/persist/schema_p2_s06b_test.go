package persist_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-S06b schema (00049): one append-only audit row per GM realm node set,
// keyed by character and request_id; the nodes are at least 1, the
// operator and the request ID are not empty, the character exists. The
// command's operation GM_SET_REALM_NODE is a stored request operation.
func TestGMRealmNodeSetsSchema(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	put := func(char int64, req, op string, from, to int) error {
		return exec(t, f, `INSERT INTO gm_realm_node_sets (character_id, request_id, account_id, operator, node_from,
			node_to, config_hash, set_at) VALUES ($1, $2, $3, $4, $5, $6, 'cfg', $7)`, char, req, acctA, op, from, to, s03t0)
	}
	wantOK(t, "row", put(charA, "r1", "gm", 1, 4))
	wantCode(t, "same request", put(charA, "r1", "gm", 4, 2), codeUnique)
	wantCode(t, "unknown character", put(999, "r2", "gm", 1, 2), codeForeignKey)
	wantCode(t, "empty request", put(charA, "", "gm", 1, 2), codeCheck)
	wantCode(t, "empty operator", put(charA, "r3", "", 1, 2), codeCheck)
	wantCode(t, "node 0", put(charA, "r4", "gm", 1, 0), codeCheck)
	wantCode(t, "from 0", put(charA, "r5", "gm", 0, 2), codeCheck)
	wantCode(t, "update", exec(t, f, `UPDATE gm_realm_node_sets SET node_to = 5`), codeRestrict)
	wantCode(t, "delete", exec(t, f, `DELETE FROM gm_realm_node_sets`), codeRestrict)
	for _, table := range []string{"asset_requests", "account_asset_requests"} {
		var def string
		if err := f.Pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, table+"_operation_check").Scan(&def); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(def, "'GM_SET_REALM_NODE'") || !strings.Contains(def, "'QUEST_PIN_SET'") {
			t.Errorf("%s operations: %s", table, def)
		}
	}
}
