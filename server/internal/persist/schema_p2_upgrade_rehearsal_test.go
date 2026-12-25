package persist_test

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// Pre-deploy rehearsal of the P1 -> P2 upgrade (P2 first deploy to the dev
// host). The schema is first migrated only to 00006 (the last P1 migration),
// filled with P1-shaped rows, then migrated to the latest version. It checks
// that every P1 row survives unchanged, that only bot_ accounts get the test
// mark, that the P2 tables exist and that the key constraints reject the bad
// rows by SQLSTATE. The wall time of each phase is logged (go test -v).

const rehearsalP1Rows = `
SELECT 'accounts', coalesce(jsonb_agg(to_jsonb(t) - 'is_test' - 'agreement_version' - 'agreement_accepted_at' ORDER BY account_id), '[]') FROM accounts t
UNION ALL SELECT 'account_credentials', coalesce(jsonb_agg(to_jsonb(t) ORDER BY credential_id), '[]') FROM account_credentials t
UNION ALL SELECT 'characters', coalesce(jsonb_agg(to_jsonb(t) ORDER BY character_id), '[]') FROM characters t
UNION ALL SELECT 'character_names', coalesce(jsonb_agg(to_jsonb(t) ORDER BY name_norm), '[]') FROM character_names t
UNION ALL SELECT 'character_world_state', coalesce(jsonb_agg(to_jsonb(t) - 'statuses' - 'shields' ORDER BY character_id), '[]') FROM character_world_state t`

// rehearsalSnapshot returns each P1 table as one JSON text, P1 columns only:
// the columns the upgrade adds (accounts.is_test from 00007,
// character_world_state.statuses and shields from 00019, accounts
// agreement_version and agreement_accepted_at from 00051) are left out here
// and checked on their own (test mark below, new world-state columns at
// their defaults), so every P1 column is still compared before and after.
func rehearsalSnapshot(t *testing.T, ctx context.Context, f *persisttest.Fixture) map[string]string {
	t.Helper()
	rows, err := f.Pool.Query(ctx, rehearsalP1Rows)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, body string
		if err := rows.Scan(&name, &body); err != nil {
			t.Fatalf("snapshot scan: %v", err)
		}
		out[name] = body
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRehearsalUpgradeFromP1End(t *testing.T) {
	t.Parallel()
	migs, err := persist.Embedded()
	if err != nil || len(migs) < 15 || migs[5].Name != "00006_character_world_state.sql" {
		t.Fatalf("embedded migrations: %d %v", len(migs), err)
	}
	begin := time.Now()
	f := persisttest.NewWithMigrations(t, migs[:6])
	t.Logf("rehearsal: schema %s at 00006 in %v", f.Schema, time.Since(begin).Round(time.Millisecond))
	ctx, cancel := context.WithTimeout(context.Background(), 2*persisttest.Timeout)
	defer cancel()

	// A P1 database has no P2 objects yet.
	var has bool
	if err := f.Pool.QueryRow(ctx, "SELECT to_regclass('items') IS NOT NULL").Scan(&has); err != nil || has {
		t.Fatalf("items exists before the upgrade (%v %v)", has, err)
	}

	// P1-shaped data: three players (one with a look-alike name), two bots
	// (one upper case), characters with last login and world position.
	logins := []struct {
		id    int64
		name  string
		isBot bool
	}{
		{1, "alice", false}, {2, "robot_1", false}, {3, "my_bot_1", false}, {4, "bot_0001", true}, {5, "BOT_0002", true},
	}
	lastLogin := s03t0.Add(-90 * time.Minute)
	for _, l := range logins {
		mustExec(t, f, `INSERT INTO accounts (account_id, created_at, updated_at) VALUES ($1, $2, $2)`, l.id, s03t0)
		mustExec(t, f, `INSERT INTO account_credentials (credential_id, account_id, method, identifier, secret_hash,
			created_at, updated_at) VALUES ($1, $2, 'PASSWORD', $3, '$argon2id$x', $4, $4)`, l.id+100, l.id, l.name, s03t0)
		char := l.id + 10
		mustExec(t, f, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, last_login_at, created_at, updated_at) VALUES ($1, $2, 0, 'qmj', $3, '{"hair":1}', $4, $5, $6, $6)`,
			char, l.id, "角"+l.name, "cr-"+l.name, lastLogin, s03t0)
		mustExec(t, f, `INSERT INTO character_names (name_norm, character_id, display_name, held_since)
			VALUES ($1, $2, $3, $4)`, "角"+l.name, char, "角"+l.name, s03t0)
		mustExec(t, f, `INSERT INTO character_world_state (character_id, map_id, pos_x_mm, pos_y_mm, hp, mp, cooldowns,
			snapshot_at, updated_at) VALUES ($1, 'w01', $2, $3, 900, 400, '{"skill_a":123456}', $4, $4)`,
			char, 10_000+l.id*1000, 20_000+l.id*1000, s03t0)
	}
	before := rehearsalSnapshot(t, ctx, f)

	// Upgrade to the latest version in one run.
	start := time.Now()
	n, err := persist.Migrate(ctx, f.Pool, migs)
	upgrade := time.Since(start)
	if err != nil || n != len(migs)-6 {
		t.Fatalf("upgrade applied %d of %d: %v", n, len(migs)-6, err)
	}
	t.Logf("rehearsal: upgrade 00007..%05d (%d migrations) in %v", len(migs), n, upgrade.Round(time.Millisecond))

	t.Run("P1 data kept", func(t *testing.T) {
		after := rehearsalSnapshot(t, ctx, f)
		for name, want := range before {
			if after[name] != want {
				t.Errorf("table %s changed by the upgrade:\n before %s\n after  %s", name, want, after[name])
			}
		}
		var count int
		if err := f.Pool.QueryRow(ctx, "SELECT count(*) FROM character_world_state WHERE map_id = 'w01'").Scan(&count); err != nil || count != len(logins) {
			t.Errorf("world positions %d (%v), want %d", count, err, len(logins))
		}
		// 00019 adds statuses and shields: P1 rows take the empty array,
		// the same as "no status, no shield", and nothing else.
		var other int
		if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM character_world_state
			WHERE statuses <> '[]'::jsonb OR shields <> '[]'::jsonb`).Scan(&other); err != nil || other != 0 {
			t.Errorf("P1 world states with non-default statuses or shields: %d (%v), want 0", other, err)
		}
		// 00051 adds the accepted agreement: P1 accounts accepted none.
		if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM accounts
			WHERE agreement_version IS NOT NULL OR agreement_accepted_at IS NOT NULL`).Scan(&other); err != nil || other != 0 {
			t.Errorf("P1 accounts with an agreement: %d (%v), want 0", other, err)
		}
	})

	t.Run("test mark only on bot_ accounts", func(t *testing.T) {
		for _, l := range logins {
			var got bool
			if err := f.Pool.QueryRow(ctx, "SELECT is_test FROM accounts WHERE account_id = $1", l.id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != l.isBot {
				t.Errorf("account %s: is_test = %v, want %v", l.name, got, l.isBot)
			}
		}
	})

	t.Run("P2 tables exist", func(t *testing.T) {
		for _, tbl := range []string{"asset_requests", "containers", "items", "wallets", "wallet_entries",
			"kill_settlements", "equipment_instances", "item_events"} {
			var ok bool
			if err := f.Pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", tbl).Scan(&ok); err != nil || !ok {
				t.Errorf("table %s missing (%v)", tbl, err)
			}
		}
	})

	t.Run("key constraints hold on the upgraded data", func(t *testing.T) {
		// Character 11 (account 1) is a P1 character; give it a bag and a wallet.
		const char, bag, wallet = int64(11), int64(5001), int64(6001)
		mustExec(t, f, `INSERT INTO containers (container_id, kind, owner_character_id, owner_account_id, capacity,
			created_at, updated_at) VALUES ($1, 'BAG', $2, NULL, 30, $3, $3)`, bag, char, s03t0)
		mustExec(t, f, `INSERT INTO wallets (wallet_id, owner_character_id, owner_account_id, currency_id, balance,
			created_at, updated_at) VALUES ($1, $2, NULL, 'gold', 100, $3, $3)`, wallet, char, s03t0)

		// One instance in two places: a bag slot and a ground reference at once.
		two := item{id: 7001, kind: "EQUIPMENT", amount: 1, location: "BAG", container: bag, ckind: "BAG",
			slot: 0, ref: int64(9001), ownerChar: char, root: "kill:1"}
		wantCode(t, "instance in a container and on the ground", insertItem(t, f, two), codeCheck)
		wantOK(t, "instance in one place", insertItem(t, f, item{id: 7002, kind: "EQUIPMENT", amount: 1, location: "BAG",
			container: bag, ckind: "BAG", slot: 1, ownerChar: char, root: "kill:1"}))

		// Negative balance.
		wantCode(t, "negative wallet balance", exec(t, f, `UPDATE wallets SET balance = -1 WHERE wallet_id = $1`, wallet), codeCheck)

		// Duplicate ledger entry (same business type, id and leg).
		entry := func(id int64) error {
			return exec(t, f, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount,
				balance_before, balance_after, business_type, business_id, leg, source_class, request_id,
				root_event_id, config_hash, created_at)
				VALUES ($1, $2, 'gold', 'CREDIT', 10, 100, 110, 'KILL', 'death:1', 'owner', 'NATURAL', 'req-1',
				'kill:1', 'cfg', $3)`, id, wallet, s03t0)
		}
		wantOK(t, "first ledger entry", entry(1))
		wantCode(t, "duplicate ledger entry", entry(2), codeUnique)

		// Duplicate request_id for one character.
		req := func() error {
			return exec(t, f, `INSERT INTO asset_requests (character_id, request_id, sub_key, operation, request_hash,
				status, result, root_event_id, config_hash, accepted_at, committed_at, retain_until)
				VALUES ($1, 'req-dup', '', 'ITEM_MOVE', 'h', 'SUCCESS', '\x00', 'root-1', 'cfg', $2, $2, $3)`,
				char, s03t0, s03t0.Add(time.Hour))
		}
		wantOK(t, "first request result", req())
		wantCode(t, "duplicate request_id", req(), codeUnique)

		// Duplicate death settlement.
		settle := func() error {
			return exec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node,
				seed_version, participants, qualification, owner_kind, plan_hash, config_hash, killed_at, committed_at)
				VALUES ('death:dup', 'w01', 'm1', 0, 'v1', '[]', '{}', 'NONE', 'ph', 'cfg', $1, $1)`, s03t0)
		}
		wantOK(t, "first settlement", settle())
		wantCode(t, "duplicate death settlement", settle(), codeUnique)
	})

	t.Run("second run is a no-op", func(t *testing.T) {
		n, err := persist.Migrate(ctx, f.Pool, migs)
		if err != nil || n != 0 {
			t.Errorf("second run applied %d, %v", n, err)
		}
	})
	t.Logf("rehearsal: total %v", time.Since(begin).Round(time.Millisecond))
}
