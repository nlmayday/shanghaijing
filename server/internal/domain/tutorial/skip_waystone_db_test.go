package tutorial_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
)

// The forced flow's waystone (P2-D05, 总指挥 2026-12-30): step 1 walks the
// new character into the 青丘驿 waystone, which opens the teleport routes
// back to 青丘 (24§6.1). A one-click skip passes over that step, so the
// skip's own transaction activates the waystone: afterwards the TELEPORT
// check (landmarkdb.IsActivated) passes. A skip retried under its request
// ID writes nothing more.
func TestSkipAllActivatesTheStartWaystone(t *testing.T) {
	v := newEnv(t, 20)
	v.completeForced(t, char1, acct)
	ok(t, v.skipAll(t, char2, acct, "skip-1"))
	if !activated(t, v, char2) {
		t.Fatal("skip did not activate lm_qh_waystone")
	}
	ok(t, v.skipAll(t, char2, acct, "skip-1"))
	if n := v.int(t, `SELECT count(*) FROM landmark_discoveries WHERE character_id = $1`, char2); n != 1 {
		t.Fatalf("%d landmark rows after a retried skip", n)
	}
	if activated(t, v, char3) {
		t.Fatal("another character activated")
	}
}

// A character that walked into the waystone before skipping keeps its own
// activation row.
func TestSkipAllKeepsAnEarlierActivation(t *testing.T) {
	v := newEnv(t, 20)
	v.completeForced(t, char1, acct)
	v.exec(t, `INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at, request_id, root_event_id)
		VALUES ($1, 'lm_qh_waystone', 'w01', $2, 'walked', 'walked')`, char2, t0)
	ok(t, v.skipAll(t, char2, acct, "skip-1"))
	if got := v.str(t, `SELECT request_id FROM landmark_discoveries WHERE character_id = $1 AND landmark_id = 'lm_qh_waystone'`, char2); got != "walked" {
		t.Fatalf("earlier activation replaced by %q", got)
	}
}

func activated(t *testing.T, v *env, c int64) bool {
	t.Helper()
	found, err := landmarkdb.IsActivated(context.Background(), v.f.Pool, c, "lm_qh_waystone")
	if err != nil {
		t.Fatal(err)
	}
	return found
}
