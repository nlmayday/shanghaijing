package accountdb

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

var t0 = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

var p1Tables = []string{"accounts", "account_credentials", "characters", "character_names", "character_world_state"}

// From an empty schema every migration runs and creates the P1 tables; a
// second run changes nothing.
func TestMigrationsCreateP1TablesIdempotently(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	ctx := context.Background()
	for _, tbl := range p1Tables {
		var ok bool
		if err := f.Pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", tbl).Scan(&ok); err != nil || !ok {
			t.Errorf("table %s missing (%v)", tbl, err)
		}
	}
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(migs) < 6 {
		t.Fatalf("%d migrations, want at least 6", len(migs))
	}
	if n, err := persist.Migrate(ctx, f.Pool, migs); err != nil || n != 0 {
		t.Errorf("second run applied %d, %v", n, err)
	}
}

func newAccount(t *testing.T, s *Store, id int64, login string) account.Account {
	t.Helper()
	a := account.Account{ID: id, AuthState: account.AuthAuthenticated, CreatedAt: t0, UpdatedAt: t0}
	c := account.Credential{ID: id + 1000, AccountID: id, Method: account.MethodPwd,
		Identifier: login, SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: t0, UpdatedAt: t0}
	if err := s.CreateAccount(context.Background(), a, c); err != nil {
		t.Fatalf("create account: %v", err)
	}
	return a
}

// The realname state defaults to UNVERIFIED, never ADULT (DEC-2026-106⑤).
func TestRealnameDefaultsToUnverified(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	newAccount(t, s, 1, "alice")
	got, err := s.AccountByID(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.RealnameState != account.RealnameUnverified || got.Status != account.StatusNormal ||
		got.DeletionState != account.DeletionNone || got.SessionVersion != 0 {
		t.Errorf("account %+v", got)
	}
	var raw string
	if _, err := f.Pool.Exec(context.Background(),
		"INSERT INTO accounts (account_id, created_at, updated_at) VALUES (2, $1, $1)", t0); err != nil {
		t.Fatal(err)
	}
	if err := f.Pool.QueryRow(context.Background(), "SELECT realname_state FROM accounts WHERE account_id = 2").Scan(&raw); err != nil || raw != "UNVERIFIED" {
		t.Errorf("column default %q (%v)", raw, err)
	}
}

func character(id, acct int64, slot int, name, req string) account.Character {
	return account.Character{ID: id, AccountID: acct, Slot: slot, ClassID: "qmj", DisplayName: name,
		Appearance: map[string]string{"body": "a"}, CreateRequestID: req, CreatedAt: t0, UpdatedAt: t0}
}

// Two concurrent inserts of the same normalised name: exactly one wins.
func TestConcurrentSameNormalisedNameOnlyOneSucceeds(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	newAccount(t, s, 1, "alice")
	newAccount(t, s, 2, "bob")
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := character(int64(100+i), int64(1+i), 0, "青云", "r")
			errs[i] = s.CreateCharacter(context.Background(), c, "青云")
		}()
	}
	wg.Wait()
	ok, taken := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, account.ErrNameTaken):
			taken++
		default:
			t.Errorf("unexpected error %v", err)
		}
	}
	if ok != 1 || taken != 1 {
		t.Fatalf("ok=%d taken=%d", ok, taken)
	}
	var n int
	if err := f.Pool.QueryRow(context.Background(), "SELECT count(*) FROM characters").Scan(&n); err != nil || n != 1 {
		t.Errorf("characters %d (%v): loser's row must roll back", n, err)
	}
}

// Repository round trip: lookup by id and identifier, list by account,
// duplicate identifier, slot and request, session version CAS.
func TestRepositoryRoundTrip(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	newAccount(t, s, 1, "alice")
	dup := account.Credential{ID: 9, AccountID: 1, Method: account.MethodPwd, Identifier: "alice", SecretHash: "x", CreatedAt: t0, UpdatedAt: t0}
	if err := s.CreateAccount(ctx, account.Account{ID: 3, CreatedAt: t0, UpdatedAt: t0}, dup); !errors.Is(err, account.ErrIdentifierTaken) {
		t.Errorf("duplicate identifier: %v", err)
	}
	if _, err := s.AccountByID(ctx, 3); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("rolled back account visible: %v", err)
	}
	cred, err := s.CredentialByIdentifier(ctx, account.MethodPwd, "alice")
	if err != nil || cred.AccountID != 1 || cred.SecretHash == "" {
		t.Errorf("credential %+v %v", cred, err)
	}
	if _, err := s.CredentialByIdentifier(ctx, account.MethodPwd, "nobody"); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("missing credential: %v", err)
	}
	if err := s.CreateCharacter(ctx, character(10, 1, 1, "乙", "r2"), "乙"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateCharacter(ctx, character(11, 1, 0, "甲", "r1"), "甲"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateCharacter(ctx, character(12, 1, 0, "丙", "r3"), "丙"); !errors.Is(err, account.ErrSlotTaken) {
		t.Errorf("slot taken: %v", err)
	}
	if err := s.CreateCharacter(ctx, character(13, 1, 2, "丁", "r1"), "丁"); !errors.Is(err, account.ErrDuplicateRequest) {
		t.Errorf("duplicate request: %v", err)
	}
	list, err := s.CharactersByAccount(ctx, 1)
	if err != nil || len(list) != 2 || list[0].ID != 11 || list[1].ID != 10 || list[0].Appearance["body"] != "a" {
		t.Errorf("list %+v %v", list, err)
	}
	if c, err := s.CharacterByRequest(ctx, 1, "r2"); err != nil || c.ID != 10 {
		t.Errorf("by request %+v %v", c, err)
	}
	if c, err := s.CharacterByID(ctx, 11); err != nil || c.DisplayName != "甲" || c.LastMapID != "" {
		t.Errorf("by id %+v %v", c, err)
	}
	if taken, err := s.NameTaken(ctx, "甲"); err != nil || !taken {
		t.Errorf("name taken %v %v", taken, err)
	}
	v, err := s.BumpSessionVersion(ctx, 1, 0, t0.Add(time.Minute))
	if err != nil || v != 1 {
		t.Errorf("bump %d %v", v, err)
	}
	if _, err := s.BumpSessionVersion(ctx, 1, 0, t0); !errors.Is(err, account.ErrStaleSessionVersion) {
		t.Errorf("stale bump: %v", err)
	}
}

// RecordLogin stamps characters.last_login_at and touches updated_at; a
// missing character is ErrNotFound; the list read serves the new value.
func TestRecordLoginStampsLastLogin(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	newAccount(t, s, 1, "alice")
	if err := s.CreateCharacter(ctx, character(10, 1, 0, "甲", "r1"), "甲"); err != nil {
		t.Fatal(err)
	}
	if c, err := s.CharacterByID(ctx, 10); err != nil || c.LastLoginAt != nil {
		t.Fatalf("fresh character last login %+v %v", c.LastLoginAt, err)
	}
	at := t0.Add(time.Hour)
	if err := s.RecordLogin(ctx, 10, at); err != nil {
		t.Fatal(err)
	}
	list, err := s.CharactersByAccount(ctx, 1)
	if err != nil || len(list) != 1 || list[0].LastLoginAt == nil || !list[0].LastLoginAt.Equal(at) || !list[0].UpdatedAt.Equal(at) {
		t.Errorf("after record: %+v %v, want last login and updated_at %v", list, err, at)
	}
	if err := s.RecordLogin(ctx, 999, at); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("missing character: %v", err)
	}
}

// UpdateSecretHash replaces the hash only while it still equals the one the
// caller verified (rehash on login, ISS-150), so a concurrent password
// change is never overwritten.
func TestUpdateSecretHashComparesOldValue(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	newAccount(t, s, 1, "alice")
	c, err := s.CredentialByIdentifier(ctx, account.MethodPwd, "alice")
	if err != nil {
		t.Fatal(err)
	}
	const newer = "$argon2id$v=19$m=2,t=2,p=1$c2FsdA$aGFzaA"
	ok, err := s.UpdateSecretHash(ctx, c.ID, c.SecretHash, newer, t0.Add(time.Minute))
	if err != nil || !ok {
		t.Fatalf("update %v %v", ok, err)
	}
	if got, _ := s.CredentialByIdentifier(ctx, account.MethodPwd, "alice"); got.SecretHash != newer || !got.UpdatedAt.Equal(t0.Add(time.Minute)) {
		t.Errorf("stored %+v", got)
	}
	if ok, err := s.UpdateSecretHash(ctx, c.ID, c.SecretHash, "$argon2id$x", t0); err != nil || ok {
		t.Errorf("stale update %v %v", ok, err)
	}
	if got, _ := s.CredentialByIdentifier(ctx, account.MethodPwd, "alice"); got.SecretHash != newer {
		t.Errorf("stale update overwrote: %q", got.SecretHash)
	}
}
