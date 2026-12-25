package persist_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

const mapDiscoveriesMigration = "_map_discoveries.sql"

// map_discoveries (总指挥 2026-12-25, ISS-321): one row per character and
// map entered. The migration backfills what the database already knows a
// character entered: the map it was saved on (character_world_state) and
// the maps of its activated waystones (landmark_discoveries), each once.
func TestMapDiscoveriesBackfill(t *testing.T) {
	t.Parallel()
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	at := -1
	for i, m := range migs {
		if strings.HasSuffix(m.Name, mapDiscoveriesMigration) {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("no migration *%s", mapDiscoveriesMigration)
	}
	f := persisttest.NewWithMigrations(t, migs[:at])
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO character_world_state (character_id, map_id, pos_x_mm, pos_y_mm, hp, mp, snapshot_at, updated_at)
		VALUES ($1, 'w02', 1, 1, 1, 1, $2, $2), ($3, 'w01', 1, 1, 1, 1, $2, $2)`, charA, s03t0, charB)
	mustExec(t, f, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at, request_id, root_event_id)
		VALUES ($1, 'lm_bs_waystone', 'w02', $2, 'r1', 'r1'), ($1, 'lm_cy_waystone', 'w03', $2, 'r2', 'r2')`, charA, s03t0)
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	if n, err := persist.Migrate(ctx, f.Pool, migs); err != nil || n != len(migs)-at {
		t.Fatalf("forward run applied %d of %d: %v", n, len(migs)-at, err)
	}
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
	if want := "11:w02,11:w03,12:w01"; strings.Join(got, ",") != want {
		t.Fatalf("backfilled %v, want %s", got, want)
	}
	wantCode(t, "same map twice", exec(t, f, `INSERT INTO map_discoveries (character_id, map_id, discovered_at)
		VALUES ($1, 'w02', $2)`, charA, s03t0), codeUnique)
	wantCode(t, "empty map", exec(t, f, `INSERT INTO map_discoveries (character_id, map_id, discovered_at)
		VALUES ($1, '', $2)`, charA, s03t0), codeCheck)
	wantCode(t, "unknown character", exec(t, f, `INSERT INTO map_discoveries (character_id, map_id, discovered_at)
		VALUES (999, 'w01', $1)`, s03t0), codeForeignKey)
	wantCode(t, "append-only", exec(t, f, `DELETE FROM map_discoveries`), codeRestrict)
}
