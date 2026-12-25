package landmarkdb_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/shopdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

var t0 = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

type fixture struct {
	f     *persisttest.Fixture
	store *landmarkdb.Store
	clk   *clock.Fake
}

// newFixture creates account 1 with character 101.
func newFixture(t *testing.T) fixture {
	t.Helper()
	f := persisttest.New(t)
	db := accountdb.New(f.Pool)
	ctx := context.Background()
	a := account.Account{ID: 1, AuthState: account.AuthAuthenticated, CreatedAt: t0, UpdatedAt: t0}
	cred := account.Credential{ID: 1001, AccountID: 1, Method: account.MethodPwd, Identifier: "alice",
		SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: t0, UpdatedAt: t0}
	if err := db.CreateAccount(ctx, a, cred); err != nil {
		t.Fatalf("create account: %v", err)
	}
	ch := account.Character{ID: 101, AccountID: 1, ClassID: "qmj", DisplayName: "青云",
		Appearance: map[string]string{"preset_id": "p1"}, CreateRequestID: "r1", CreatedAt: t0, UpdatedAt: t0}
	if err := db.CreateCharacter(ctx, ch, "青云"); err != nil {
		t.Fatalf("create character: %v", err)
	}
	clk := clock.NewFake(t0)
	return fixture{f: f, store: landmarkdb.New(f.Pool, clk), clk: clk}
}

func act(c port.CharacterID, landmark string) port.WaystoneActivation {
	return port.WaystoneActivation{Character: c, RequestID: "waystone:101:" + landmark, LandmarkID: landmark, Map: "w01"}
}

func (x fixture) rows(t *testing.T) int {
	t.Helper()
	var n int
	if err := x.f.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM landmark_discoveries WHERE character_id = 101`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The first activation writes one row stamped by the clock and reports
// FirstActivation.
func TestActivateFirstWritesOnce(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	res, err := x.store.ActivateWaystone(context.Background(), act(101, "lm_qh_camp"))
	if err != nil || !res.FirstActivation {
		t.Fatalf("first activation %+v %v", res, err)
	}
	var (
		at        time.Time
		req, root string
		m         string
	)
	if err := x.f.Pool.QueryRow(context.Background(), `SELECT discovered_at, request_id, root_event_id, map_id
		FROM landmark_discoveries WHERE character_id = 101 AND landmark_id = 'lm_qh_camp'`).
		Scan(&at, &req, &root, &m); err != nil {
		t.Fatal(err)
	}
	if !at.Equal(t0) || req != "waystone:101:lm_qh_camp" || root != req || m != "w01" {
		t.Errorf("row at=%v req=%q root=%q map=%q", at, req, root, m)
	}
}

// A resend of the same request (every later walk-in) writes nothing and
// returns the first result; another waystone is its own activation.
func TestActivateIdempotent(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	first, err := x.store.ActivateWaystone(context.Background(), act(101, "lm_qh_camp"))
	if err != nil {
		t.Fatal(err)
	}
	x.clk.Advance(time.Hour)
	again, err := x.store.ActivateWaystone(context.Background(), act(101, "lm_qh_camp"))
	if err != nil || again != first {
		t.Errorf("resend %+v %v, want the first result %+v", again, err, first)
	}
	if n := x.rows(t); n != 1 {
		t.Errorf("rows after resend %d, want 1", n)
	}
	if res, err := x.store.ActivateWaystone(context.Background(), act(101, "lm_cy_camp")); err != nil || !res.FirstActivation {
		t.Errorf("second waystone %+v %v", res, err)
	}
}

// A different request ID for an activated waystone writes nothing and is
// not a first activation; one request ID naming another waystone is
// REQUEST_ID_REUSED.
func TestActivateOtherRequestAndReuse(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	if _, err := x.store.ActivateWaystone(context.Background(), act(101, "lm_qh_camp")); err != nil {
		t.Fatal(err)
	}
	other := act(101, "lm_qh_camp")
	other.RequestID = "gm:restore:1"
	if res, err := x.store.ActivateWaystone(context.Background(), other); err != nil || res.FirstActivation {
		t.Errorf("other request on an activated waystone %+v %v", res, err)
	}
	reused := act(101, "lm_cy_camp")
	reused.RequestID = "waystone:101:lm_qh_camp"
	_, err := x.store.ActivateWaystone(context.Background(), reused)
	if code := port.CodeOf(err); code != pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED {
		t.Errorf("reused id for another waystone: %v (code %v)", err, code)
	}
	if n := x.rows(t); n != 1 {
		t.Errorf("rows %d, want 1", n)
	}
}

// Concurrent walk-ins commit once and all see the first result.
func TestActivateConcurrent(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	var wg sync.WaitGroup
	results := make([]port.WaystoneResult, 6)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := x.store.ActivateWaystone(context.Background(), act(101, "lm_qh_camp"))
			if err != nil {
				t.Errorf("activate %d: %v", i, err)
			}
			results[i] = res
		}()
	}
	wg.Wait()
	for i, r := range results {
		if !r.FirstActivation {
			t.Errorf("result %d %+v, want the first result", i, r)
		}
	}
	if n := x.rows(t); n != 1 {
		t.Errorf("rows %d, want 1", n)
	}
}

// An unknown character is CHARACTER_NOT_FOUND; an activation missing its
// request, waystone or map is refused before the database.
func TestActivateRefusals(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	_, err := x.store.ActivateWaystone(context.Background(), act(999, "lm_qh_camp"))
	if code := port.CodeOf(err); code != pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND {
		t.Errorf("unknown character: %v (code %v)", err, code)
	}
	for _, bad := range []port.WaystoneActivation{
		{Character: 101, LandmarkID: "lm_qh_camp", Map: "w01"},
		{Character: 101, RequestID: "waystone:101:", Map: "w01"},
		{Character: 101, RequestID: "waystone:101:lm_qh_camp", LandmarkID: "lm_qh_camp"},
	} {
		if _, err := x.store.ActivateWaystone(context.Background(), bad); err == nil {
			t.Errorf("activation %+v accepted", bad)
		}
	}
	if n := x.rows(t); n != 0 {
		t.Errorf("rows %d, want 0", n)
	}
}

// The teleport reads (P2-B12): one waystone, and the character's whole set.
func TestActivatedReads(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	for _, lm := range []string{"lm_qh_camp", "lm_kl_camp"} {
		if _, err := x.store.ActivateWaystone(ctx, act(101, lm)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := landmarkdb.Activated(ctx, x.f.Pool, 101)
	if err != nil || len(got) != 2 || !got["lm_qh_camp"] || !got["lm_kl_camp"] {
		t.Errorf("Activated = %v %v", got, err)
	}
	for lm, want := range map[string]bool{"lm_kl_camp": true, "lm_hs_camp": false} {
		if ok, err := landmarkdb.IsActivated(ctx, x.f.Pool, 101, lm); err != nil || ok != want {
			t.Errorf("IsActivated(%s) = %v %v, want %v", lm, ok, err, want)
		}
	}
	if none, err := landmarkdb.Activated(ctx, x.f.Pool, 999); err != nil || len(none) != 0 {
		t.Errorf("unknown character: %v %v", none, err)
	}
}

// P2-S07e (00048): an ordinary landmark's discovery is recorded in the
// same table, marked waystone = false; it counts for the quest prefill
// but not for the teleport reads or the pharmacy tier.
func TestPlainDiscoveryIsNotAWaystone(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	plain := port.WaystoneActivation{Character: 101, RequestID: "landmark:101:lm_qh_duanwei", LandmarkID: "lm_qh_duanwei",
		Map: "w02", Plain: true}
	if res, err := x.store.ActivateWaystone(ctx, plain); err != nil || !res.FirstActivation {
		t.Fatalf("plain discovery %+v %v", res, err)
	}
	if res, err := x.store.ActivateWaystone(ctx, plain); err != nil || !res.FirstActivation || x.rows(t) != 1 {
		t.Fatalf("resend %+v %v (%d rows)", res, err, x.rows(t))
	}
	var way bool
	if err := x.f.Pool.QueryRow(ctx, `SELECT waystone FROM landmark_discoveries WHERE character_id = 101
		AND landmark_id = 'lm_qh_duanwei'`).Scan(&way); err != nil || way {
		t.Fatalf("waystone column %v %v", way, err)
	}
	if _, err := x.store.ActivateWaystone(ctx, act(101, "lm_qh_camp")); err != nil {
		t.Fatal(err)
	}
	got, err := landmarkdb.Activated(ctx, x.f.Pool, 101)
	if err != nil || len(got) != 1 || !got["lm_qh_camp"] {
		t.Errorf("Activated = %v %v", got, err)
	}
	if ok, err := landmarkdb.IsActivated(ctx, x.f.Pool, 101, "lm_qh_duanwei"); err != nil || ok {
		t.Errorf("IsActivated(plain) = %v %v", ok, err)
	}
	maps, err := shopdb.ActivatedMaps(ctx, x.f.Pool, 101)
	if err != nil || len(maps) != 1 || maps[0] != "w01" {
		t.Errorf("ActivatedMaps = %v %v", maps, err)
	}
}
