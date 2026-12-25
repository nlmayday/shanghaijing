package discoverydb_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/discoverydb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

var t0 = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)

type fixture struct {
	f     *persisttest.Fixture
	store *discoverydb.Store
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
	return fixture{f: f, store: discoverydb.New(f.Pool, clk), clk: clk}
}

// The first entry writes one row stamped by the clock; a repeat is no
// error and keeps the first stamp.
func TestDiscoverMapIsIdempotent(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	if err := x.store.DiscoverMap(ctx, 101, "w01"); err != nil {
		t.Fatal(err)
	}
	x.clk.Advance(time.Hour)
	if err := x.store.DiscoverMap(ctx, 101, "w01"); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	var n int
	var at time.Time
	if err := x.f.Pool.QueryRow(ctx, `SELECT count(*), min(discovered_at) FROM map_discoveries WHERE character_id = 101`).
		Scan(&n, &at); err != nil {
		t.Fatal(err)
	}
	if n != 1 || !at.Equal(t0) {
		t.Fatalf("rows %d stamped %v, want 1 at %v", n, at, t0)
	}
}

// The record is read back by a fresh store (a later login), sorted.
func TestDiscoveredMapsReadBack(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	for _, m := range []port.MapID{"w02", "w01", "town01"} {
		if err := x.store.DiscoverMap(ctx, 101, m); err != nil {
			t.Fatal(err)
		}
	}
	got, err := discoverydb.New(x.f.Pool, x.clk).DiscoveredMaps(ctx, 101)
	if err != nil {
		t.Fatal(err)
	}
	if want := []port.MapID{"town01", "w01", "w02"}; !slices.Equal(got, want) {
		t.Fatalf("maps %v, want %v", got, want)
	}
	none, err := x.store.DiscoveredMaps(ctx, 102)
	if err != nil || len(none) != 0 {
		t.Fatalf("unknown character %v %v", none, err)
	}
}

// An empty map or an unknown character is refused.
func TestDiscoverMapRefusesBadInput(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	if err := x.store.DiscoverMap(ctx, 101, ""); err == nil {
		t.Error("empty map accepted")
	}
	if err := x.store.DiscoverMap(ctx, 999, "w01"); err == nil {
		t.Error("unknown character accepted")
	}
}
