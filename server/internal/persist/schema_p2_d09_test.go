package persist_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-D09 schema (00056): the GM quest state set's operation
// GM_SET_QUEST_STATE is a stored request operation of both request tables,
// next to the ones before it.
func TestGMQuestStateOperationSchema(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	for _, table := range []string{"asset_requests", "account_asset_requests"} {
		var def string
		if err := f.Pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, table+"_operation_check").Scan(&def); err != nil {
			t.Fatal(err)
		}
		for _, op := range []string{"'GM_SET_QUEST_STATE'", "'GM_SET_REALM_NODE'", "'GM_GRANT'"} {
			if !strings.Contains(def, op) {
				t.Errorf("%s operations miss %s: %s", table, op, def)
			}
		}
	}
}

// P2-D09 workshop equipment part (00057): the GM equip's operation
// GM_EQUIP_ITEM is a stored request operation of both request tables.
func TestGMEquipItemOperationSchema(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	for _, table := range []string{"asset_requests", "account_asset_requests"} {
		var def string
		if err := f.Pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, table+"_operation_check").Scan(&def); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(def, "'GM_EQUIP_ITEM'") || !strings.Contains(def, "'GM_SET_QUEST_STATE'") {
			t.Errorf("%s operations miss GM_EQUIP_ITEM: %s", table, def)
		}
	}
}
