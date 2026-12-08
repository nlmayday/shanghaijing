package relocdb_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/persist/relocdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

var t0 = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

type fixture struct {
	f     *persisttest.Fixture
	store *relocdb.Store
	ws    *persist.WorldStateStore
}

// newFixture creates account 1 with character 101 and a saved world state
// on w01 (snapshot at t0).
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
	return fixture{f: f, store: relocdb.New(f.Pool, clk), ws: persist.NewWorldStateStore(f.Pool, clk)}
}

func (x fixture) saveState(t *testing.T) {
	t.Helper()
	st := port.CharacterState{Character: 101, Map: "w01", PosXMM: 100, PosYMM: 200, HP: 900, MP: 300,
		SnapshotUnixMs: t0.UnixMilli()}
	if applied, err := x.ws.Save(context.Background(), st); err != nil || !applied {
		t.Fatalf("save state %v %v", applied, err)
	}
}

func exit(req string, to port.MapID) port.Relocation {
	return port.Relocation{Character: 101, RequestID: req, Reason: pb.MapTransferReason_MAP_TRANSFER_REASON_REGION_EXIT,
		From: "w01", To: to, PortalID: "w01_to_" + string(to), PosXMM: 5000, PosYMM: 6000}
}

func mustRelocate(t *testing.T, s *relocdb.Store, r port.Relocation) port.RelocationResult {
	t.Helper()
	res, err := s.Relocate(context.Background(), r)
	if err != nil {
		t.Fatalf("relocate %s: %v", r.RequestID, err)
	}
	return res
}

// One relocation moves the stored map and landing point; the snapshot
// time, HP and MP stay (the world's next snapshot is still newer).
func TestRelocateWritesMapAndLanding(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.saveState(t)
	if res := mustRelocate(t, x.store, exit("h1", "w02")); !res.FirstArrival {
		t.Errorf("first visit to w02: FirstArrival=false")
	}
	got, _, err := x.ws.Load(context.Background(), 101)
	if err != nil || got.Map != "w02" || got.PosXMM != 5000 || got.PosYMM != 6000 || got.HP != 900 ||
		got.MP != 300 || got.SnapshotUnixMs != t0.UnixMilli() {
		t.Errorf("state after relocate %+v %v", got, err)
	}
	newer := got
	newer.Map, newer.PosXMM, newer.SnapshotUnixMs = "w01", 1, t0.UnixMilli()+1
	if applied, err := x.ws.Save(context.Background(), newer); err != nil || !applied {
		t.Errorf("a newer world snapshot must still apply: %v %v", applied, err)
	}
}

// A later relocation to a reached map is not a first arrival; the source
// map counts as reached (the character stood there).
func TestRelocateFirstArrivalOnlyOnce(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.saveState(t)
	mustRelocate(t, x.store, exit("h1", "w02"))
	back := exit("h2", "w01")
	back.From = "w02"
	if res := mustRelocate(t, x.store, back); res.FirstArrival {
		t.Errorf("back to the source map w01: FirstArrival=true")
	}
	if res := mustRelocate(t, x.store, exit("h3", "w02")); res.FirstArrival {
		t.Errorf("second visit to w02: FirstArrival=true")
	}
}

// A resend with the same request ID returns the first result and changes
// nothing; the same ID with different content is REQUEST_ID_REUSED.
func TestRelocateIdempotent(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.saveState(t)
	first := mustRelocate(t, x.store, exit("h1", "w02"))
	again := mustRelocate(t, x.store, exit("h1", "w02"))
	if again != first || !again.FirstArrival {
		t.Errorf("resend %+v, want the first result %+v", again, first)
	}
	var n int
	if err := x.f.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM character_relocations WHERE character_id = 101`).Scan(&n); err != nil || n != 1 {
		t.Errorf("relocation rows %d %v, want 1", n, err)
	}
	_, err := x.store.Relocate(context.Background(), exit("h1", "w03"))
	if code := port.CodeOf(err); code != pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED {
		t.Errorf("reused id with other content: %v (code %v)", err, code)
	}
}

// Concurrent resends commit once and all see the first result.
func TestRelocateConcurrentResends(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.saveState(t)
	var wg sync.WaitGroup
	results := make([]port.RelocationResult, 6)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := x.store.Relocate(context.Background(), exit("h1", "w02"))
			if err != nil {
				t.Errorf("relocate %d: %v", i, err)
			}
			results[i] = res
		}()
	}
	wg.Wait()
	for i, r := range results {
		if !r.FirstArrival {
			t.Errorf("result %d: FirstArrival=false, want every resend to see the first result", i)
		}
	}
}

// An unknown character is refused with CHARACTER_NOT_FOUND and leaves no
// trace.
func TestRelocateUnknownCharacter(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	r := exit("h1", "w02")
	r.Character = 999
	_, err := x.store.Relocate(context.Background(), r)
	if code := port.CodeOf(err); code != pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND {
		t.Errorf("unknown character: %v (code %v)", err, code)
	}
}

// Without a world state row yet (entered, no snapshot taken) the
// relocation still commits arrival and request; the world's save after
// the join creates the row.
func TestRelocateWithoutWorldStateRow(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	if res := mustRelocate(t, x.store, exit("h1", "w02")); !res.FirstArrival {
		t.Errorf("FirstArrival=false")
	}
	if _, found, err := x.ws.Load(context.Background(), 101); err != nil || found {
		t.Errorf("no row must be created: found=%v err=%v", found, err)
	}
}

// The fee hook runs inside the transaction: its refusal rolls back the
// position, the arrival and the request record.
func TestRelocateFeeRefusalRollsBack(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.saveState(t)
	refuse := &port.Error{Code: pb.ErrorCode_ERROR_CODE_WORLD_BUSY, Detail: "fee"}
	s := x.store.WithFees(relocdb.FeeFunc(func(context.Context, pgx.Tx, port.Relocation) error { return refuse }))
	if _, err := s.Relocate(context.Background(), exit("h1", "w02")); !errors.Is(err, refuse) {
		t.Fatalf("fee refusal: %v", err)
	}
	got, _, _ := x.ws.Load(context.Background(), 101)
	if got.Map != "w01" {
		t.Errorf("map %s after a refused fee, want w01", got.Map)
	}
	if res := mustRelocate(t, x.store, exit("h1", "w02")); !res.FirstArrival {
		t.Errorf("after the rollback the arrival must still be first")
	}
}

// The relocation record and the arrival rows are append-only.
func TestRelocationTablesAppendOnly(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.saveState(t)
	mustRelocate(t, x.store, exit("h1", "w02"))
	ctx := context.Background()
	for _, q := range []string{
		`UPDATE character_relocations SET to_map_id = 'w09'`,
		`DELETE FROM character_relocations`,
		`UPDATE character_map_arrivals SET map_id = 'w09'`,
		`DELETE FROM character_map_arrivals`,
	} {
		if _, err := x.f.Pool.Exec(ctx, q); err == nil {
			t.Errorf("%s: accepted", q)
		}
	}
}
