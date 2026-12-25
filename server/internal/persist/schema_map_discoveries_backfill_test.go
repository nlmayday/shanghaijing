package persist_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

const mapDiscoveriesBackfillMigration = "_map_discoveries_backfill.sql"

// migrationIndex is the position of the migration named *suffix in migs
// (fails the test when there is none).
func migrationIndex(t *testing.T, migs []persist.Migration, suffix string) int {
	t.Helper()
	for i, m := range migs {
		if strings.HasSuffix(m.Name, suffix) {
			return i
		}
	}
	t.Fatalf("no migration *%s", suffix)
	return -1
}

// discoveredRows lists map_discoveries as "character:map", sorted.
func discoveredRows(t *testing.T, f *persisttest.Fixture) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	rows, err := f.Pool.Query(ctx, `SELECT character_id || ':' || map_id FROM map_discoveries ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(got, ",")
}

// The second backfill (总指挥 2026-12-25, ISS-321): every character has the
// new-character start map (w01) and the main city (town01) by default, and
// the maps the database proves it entered: the saved map, activated
// waystones' maps, first arrivals (unless rolled back), committed
// relocations (destination unless voided, origin unless a compensation)
// and kills it owns. Test-range maps (test_) are not world maps. Rows
// already there keep their first time; a second run adds nothing.
func TestMapDiscoveriesSecondBackfill(t *testing.T) {
	t.Parallel()
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	at := migrationIndex(t, migs, mapDiscoveriesBackfillMigration)
	f := persisttest.NewWithMigrations(t, migs[:at])
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO character_world_state (character_id, map_id, pos_x_mm, pos_y_mm, hp, mp, snapshot_at, updated_at)
		VALUES ($1, 'w02', 1, 1, 1, 1, $2, $2)`, charA, s03t0)
	mustExec(t, f, `INSERT INTO map_discoveries (character_id, map_id, discovered_at) VALUES ($1, 'w02', $2)`, charA, s03t0)
	mustExec(t, f, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at, request_id, root_event_id)
		VALUES ($1, 'lm_cy_waystone', 'w03', $2, 'r1', 'r1')`, charA, s03t0)
	mustExec(t, f, `INSERT INTO character_map_arrivals (character_id, map_id, first_arrived_at, request_id)
		VALUES ($1, 'm_arr', $2, 'h0'), ($1, 'm_rolled', $2, 'h1')`, charA, s03t0)
	mustExec(t, f, `INSERT INTO character_relocations (character_id, request_id, reason, from_map_id, to_map_id, pos_x_mm, pos_y_mm,
		first_arrival, committed_at, compensation, voided) VALUES
		($1, 'h0', 'REGION_EXIT', 'm_from', 'm_to', 1, 1, true, $2, false, false),
		($1, 'h1', 'REGION_EXIT', 'm_from', 'm_rolled', 1, 1, true, $2, false, false),
		($1, 'h1:rollback', 'REGION_EXIT', 'm_rolled', 'm_from', 1, 1, false, $2, true, false),
		($1, 'h2', 'TELEPORT', 'm_from', 'm_void', 1, 1, false, $2, false, true),
		($1, 'h3', 'GM', 'm_from', 'test_range', 1, 1, false, $2, false, false)`, charA, s03t0)
	mustExec(t, f, `INSERT INTO kill_settlements (death_event_id, map_id, monster_template_id, node, seed_version,
		participants, qualification, owner_kind, owner_character_id, plan_hash, config_hash, killed_at, committed_at)
		VALUES ('7', 'm_kill', 'm01', 1, 'v1', '[]', '{}', 'CHARACTER', $1, 'p', 'c', $2, $2)`, charA, s03t0)
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	if n, err := persist.Migrate(ctx, f.Pool, migs); err != nil || n != len(migs)-at {
		t.Fatalf("forward run applied %d of %d: %v", n, len(migs)-at, err)
	}
	want := "11:m_arr,11:m_from,11:m_kill,11:m_to,11:town01,11:w01,11:w02,11:w03,12:town01,12:w01"
	if got := discoveredRows(t, f); got != want {
		t.Fatalf("backfilled %s, want %s", got, want)
	}
	if err := exec(t, f, migs[at].SQL); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := discoveredRows(t, f); got != want {
		t.Fatalf("after a second run %s, want %s", got, want)
	}
}
