package persist_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-S07e schema (00048): landmark_discoveries carries waystone (true for
// the rows written before, a waystone activation; false for an ordinary
// landmark's discovery); it is never null.
func TestLandmarkDiscoveriesWaystoneColumn(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	put := func(lm, req string, way any) error {
		return exec(t, f, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at,
			request_id, root_event_id, waystone) VALUES ($1, $2, 'w01', $3, $4, $4, COALESCE($5::boolean, true))`,
			charA, lm, s03t0, req, way)
	}
	wantOK(t, "default waystone", put("lm_a", "r-a", nil))
	wantOK(t, "plain", put("lm_b", "r-b", false))
	wantCode(t, "null", exec(t, f, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at,
		request_id, root_event_id, waystone) VALUES ($1, 'lm_c', 'w01', $2, 'r-c', 'r-c', NULL)`, charA, s03t0), codeNotNull)
	var way bool
	if err := f.Pool.QueryRow(t.Context(), `SELECT waystone FROM landmark_discoveries WHERE landmark_id = 'lm_a'`).
		Scan(&way); err != nil || !way {
		t.Fatalf("default %v %v", way, err)
	}
}
