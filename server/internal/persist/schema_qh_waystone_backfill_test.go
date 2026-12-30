package persist_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

const qhWaystoneBackfillMigration = "_landmark_qh_waystone_backfill.sql"

// waystoneRows lists landmark_discoveries as "character:landmark:map:waystone", sorted.
func waystoneRows(t *testing.T, f *persisttest.Fixture) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	rows, err := f.Pool.Query(ctx, `SELECT character_id || ':' || landmark_id || ':' || map_id || ':' || waystone
		FROM landmark_discoveries ORDER BY 1`)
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

// P2-D05 (总指挥 2026-12-30): the routes to 青丘 now need the 青丘驿
// waystone, which did not exist before. Every character created before the
// migration was born in that camp (w01 is everyone's start map), so each
// gets the waystone activation; a character that already has it keeps its
// row and time, and a second run adds nothing.
func TestQingqiuWaystoneBackfill(t *testing.T) {
	t.Parallel()
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	at := migrationIndex(t, migs, qhWaystoneBackfillMigration)
	f := persisttest.NewWithMigrations(t, migs[:at])
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at, request_id, root_event_id)
		VALUES ($1, 'lm_qh_waystone', 'w01', $2, 'walked', 'walked'), ($1, 'lm_bs_waystone', 'w02', $2, 'r1', 'r1')`, charA, s03t0)
	sql := migs[at].SQL
	mustExec(t, f, sql)
	want := "11:lm_bs_waystone:w02:true,11:lm_qh_waystone:w01:true,12:lm_qh_waystone:w01:true"
	if got := waystoneRows(t, f); got != want {
		t.Fatalf("after backfill\n got %s\nwant %s", got, want)
	}
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	var req string
	if err := f.Pool.QueryRow(ctx, `SELECT request_id FROM landmark_discoveries WHERE character_id = $1 AND landmark_id = 'lm_qh_waystone'`,
		charA).Scan(&req); err != nil {
		t.Fatal(err)
	}
	if req != "walked" {
		t.Fatalf("existing activation replaced: request %q", req)
	}
	mustExec(t, f, sql)
	if got := waystoneRows(t, f); got != want {
		t.Fatalf("second run changed rows: %s", got)
	}
}
