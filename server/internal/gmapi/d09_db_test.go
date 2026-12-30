package gmapi

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// Red line ③ (总指挥 2026-12-30): loot sampling only computes. On a
// temporary schema with a character holding an item and a wallet, a large
// SampleLoot call leaves every asset table (instances, equipment, item
// ledger, wallets, wallet ledger, cultivation ledger, progress, kill
// settlements and their audit, ground drops) with the same rows and the
// same content.
func TestD09SampleLootWritesNothing(t *testing.T) {
	fx := persisttest.New(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for _, sql := range []string{
		`INSERT INTO accounts (account_id, is_test, created_at, updated_at) VALUES (1, true, $1, $1)`,
		`INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance, create_request_id,
			created_at, updated_at) VALUES (11, 1, 0, 'qmj', 'c11', '{}', 'c11', $1, $1)`,
		`INSERT INTO containers (container_id, owner_character_id, kind, capacity, created_at, updated_at)
			VALUES (101, 11, 'BAG', 20, $1, $1)`,
		`INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
			container_id, container_kind, slot, owner_character_id, created_at, updated_at)
			VALUES (5001, 'STACK', 'mat_a', 3, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', 101, 'BAG', 0, 11, $1, $1)`,
		`INSERT INTO wallets (wallet_id, owner_character_id, currency_id, balance, created_at, updated_at)
			VALUES (7001, 11, 'spirit_stone', 0, $1, $1)`,
	} {
		if _, err := fx.Pool.Exec(ctx, sql, t0); err != nil {
			t.Fatalf("%q: %v", sql, err)
		}
	}
	tables := []string{"items", "equipment_instances", "item_events", "wallets", "wallet_entries", "cultivation_entries",
		"character_progress", "kill_settlements", "kill_loot_audit", "ground_drops", "pending_claims", "asset_requests"}
	state := func() map[string]string {
		out := map[string]string{}
		for _, tb := range tables {
			var n int64
			var h string
			if err := fx.Pool.QueryRow(ctx, `SELECT count(*), coalesce(md5(string_agg(t::text, '|' ORDER BY t::text)), '')
				FROM `+tb+` t`).Scan(&n, &h); err != nil {
				t.Fatalf("%s: %v", tb, err)
			}
			out[tb] = fmt.Sprintf("%d rows %s", n, h)
		}
		return out
	}
	before := state()
	f := newFixture(t, withLoot(t))
	for _, tier := range []string{"NORMAL", "ELITE", "REGION_BOSS"} {
		m := firstMonster(t, f.srv.cfg.Loot, tier)
		if resp := sample(t, f, `{"monsterId":"`+m+`","seedFrom":"1","count":2000}`); resp.GetDeaths() != 2000 {
			t.Fatalf("%s: %d deaths", tier, resp.GetDeaths())
		}
	}
	after := state()
	for _, tb := range tables {
		if before[tb] != after[tb] {
			t.Errorf("%s changed: %s → %s", tb, before[tb], after[tb])
		}
	}
}
