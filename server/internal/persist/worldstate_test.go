package persist_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

var w0 = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)

// worldFixture creates an account with character 101 and the store.
func worldFixture(t *testing.T) (*persisttest.Fixture, *persist.WorldStateStore) {
	t.Helper()
	f := persisttest.New(t)
	db := accountdb.New(f.Pool)
	ctx := context.Background()
	a := account.Account{ID: 1, AuthState: account.AuthAuthenticated, CreatedAt: w0, UpdatedAt: w0}
	cred := account.Credential{ID: 1001, AccountID: 1, Method: account.MethodPwd, Identifier: "alice",
		SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: w0, UpdatedAt: w0}
	if err := db.CreateAccount(ctx, a, cred); err != nil {
		t.Fatalf("create account: %v", err)
	}
	ch := account.Character{ID: 101, AccountID: 1, ClassID: "qmj", DisplayName: "青云",
		Appearance: map[string]string{"preset_id": "p1"}, CreateRequestID: "r1", CreatedAt: w0, UpdatedAt: w0}
	if err := db.CreateCharacter(ctx, ch, "青云"); err != nil {
		t.Fatalf("create character: %v", err)
	}
	return f, persist.NewWorldStateStore(f.Pool, clock.NewFake(w0))
}

func state(atMs int64, x int32) port.CharacterState {
	return port.CharacterState{Character: 101, Map: "w01", PosXMM: x, PosYMM: 2000, HP: 900, MP: 300,
		Cooldowns:      []port.Cooldown{{Key: "qmj_a2", ExpiresUnixMs: atMs + 5000}, {Key: "qmj_a1", ExpiresUnixMs: atMs + 800}},
		SnapshotUnixMs: atMs}
}

// No row means never entered: found=false without an error.
func TestWorldStateLoadNoRow(t *testing.T) {
	t.Parallel()
	_, s := worldFixture(t)
	st, found, err := s.Load(context.Background(), 101)
	if err != nil || found || st.Map != "" {
		t.Fatalf("load %+v %v %v", st, found, err)
	}
}

// Save then Load returns position, HP, MP, cooldown expiries (sorted, the
// ones expired at the snapshot time dropped), map and snapshot time.
func TestWorldStateRoundTrip(t *testing.T) {
	t.Parallel()
	_, s := worldFixture(t)
	ctx := context.Background()
	at := w0.UnixMilli()
	in := state(at, 1500)
	in.Cooldowns = append(in.Cooldowns, port.Cooldown{Key: "qmj_old", ExpiresUnixMs: at - 1})
	if applied, err := s.Save(ctx, in); err != nil || !applied {
		t.Fatalf("save %v %v", applied, err)
	}
	got, found, err := s.Load(ctx, 101)
	if err != nil || !found {
		t.Fatalf("load %v %v", found, err)
	}
	if got.Map != "w01" || got.PosXMM != 1500 || got.PosYMM != 2000 || got.HP != 900 || got.MP != 300 ||
		got.SnapshotUnixMs != at || len(got.Cooldowns) != 2 ||
		got.Cooldowns[0] != (port.Cooldown{Key: "qmj_a1", ExpiresUnixMs: at + 800}) ||
		got.Cooldowns[1] != (port.Cooldown{Key: "qmj_a2", ExpiresUnixMs: at + 5000}) {
		t.Errorf("loaded %+v", got)
	}
}

// Saving replaces the whole row; an older or equally old snapshot never
// overwrites a newer one.
func TestWorldStateOlderNeverOverwritesNewer(t *testing.T) {
	t.Parallel()
	_, s := worldFixture(t)
	ctx := context.Background()
	at := w0.UnixMilli()
	newer := state(at+60000, 3000)
	newer.Cooldowns = nil
	if applied, err := s.Save(ctx, state(at, 1000)); err != nil || !applied {
		t.Fatalf("first save %v %v", applied, err)
	}
	if applied, err := s.Save(ctx, newer); err != nil || !applied {
		t.Fatalf("newer save %v %v", applied, err)
	}
	for _, old := range []port.CharacterState{state(at, 1000), state(at+60000, 9999)} {
		if applied, err := s.Save(ctx, old); err != nil || applied {
			t.Errorf("stale save at %d applied=%v err=%v", old.SnapshotUnixMs, applied, err)
		}
	}
	got, _, err := s.Load(ctx, 101)
	if err != nil || got.PosXMM != 3000 || len(got.Cooldowns) != 0 || got.SnapshotUnixMs != at+60000 {
		t.Errorf("loaded %+v %v", got, err)
	}
}

// Concurrent saves from several workers leave the newest snapshot.
func TestWorldStateConcurrentSavesKeepNewest(t *testing.T) {
	t.Parallel()
	_, s := worldFixture(t)
	ctx := context.Background()
	at := w0.UnixMilli()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Save(ctx, state(at+int64(i)*1000, int32(1000+i))); err != nil {
				t.Errorf("save %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	got, _, err := s.Load(ctx, 101)
	if err != nil || got.PosXMM != 1007 {
		t.Errorf("loaded %+v %v, want the newest (x=1007)", got, err)
	}
}

// With the database unavailable, Load fails with an error (never "no
// row", so nobody enters with empty data) and so does Save.
func TestWorldStateDatabaseUnavailable(t *testing.T) {
	t.Parallel()
	f, s := worldFixture(t)
	f.Pool.Close()
	if _, found, err := s.Load(context.Background(), 101); err == nil || found {
		t.Errorf("load on a closed pool: found=%v err=%v", found, err)
	}
	if applied, err := s.Save(context.Background(), state(w0.UnixMilli(), 1)); err == nil || applied {
		t.Errorf("save on a closed pool: applied=%v err=%v", applied, err)
	}
}
