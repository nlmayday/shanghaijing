package memstore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

var ctx = context.Background()

// Everything stored in memory belongs to the local range: every account is
// test-marked, whatever the caller asked for (test-range.md TR-32).
func TestAccountsAreAllTestMarked(t *testing.T) {
	s := New(clock.NewFake(time.Unix(1_000, 0)))
	a := account.Account{ID: 7, SessionVersion: 1}
	c := account.Credential{ID: 70, AccountID: 7, Method: account.MethodPwd, Identifier: "range01", SecretHash: "h"}
	if err := s.Accounts().CreateAccount(ctx, a, c); err != nil {
		t.Fatal(err)
	}
	if err := s.Accounts().CreateAccount(ctx, account.Account{ID: 8}, c); !errors.Is(err, account.ErrIdentifierTaken) {
		t.Errorf("second account with the same name: %v", err)
	}
	if is, err := s.Accounts().IsTestAccount(ctx, 7); err != nil || !is {
		t.Errorf("IsTestAccount = %v, %v; want true", is, err)
	}
	if _, err := s.Accounts().IsTestAccount(ctx, 9); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("unknown account: %v", err)
	}
	got, err := s.Accounts().CredentialByIdentifier(ctx, account.MethodPwd, "range01")
	if err != nil || got.AccountID != 7 {
		t.Fatalf("credential %v %v", got, err)
	}
	if v, err := s.Accounts().BumpSessionVersion(ctx, 7, 1, time.Unix(2_000, 0)); err != nil || v != 2 {
		t.Errorf("bump = %d, %v", v, err)
	}
	if _, err := s.Accounts().BumpSessionVersion(ctx, 7, 1, time.Unix(2_000, 0)); !errors.Is(err, account.ErrStaleSessionVersion) {
		t.Errorf("stale bump: %v", err)
	}
}

func TestCharacters(t *testing.T) {
	s := New(clock.NewFake(time.Unix(1_000, 0)))
	ch := account.Character{ID: 11, AccountID: 7, Slot: 1, ClassID: "qmj", DisplayName: "试剑", CreateRequestID: "c1"}
	if err := s.Characters().CreateCharacter(ctx, ch, "试剑"); err != nil {
		t.Fatal(err)
	}
	if err := s.Characters().CreateCharacter(ctx, account.Character{ID: 12, AccountID: 8, Slot: 1}, "试剑"); !errors.Is(err, account.ErrNameTaken) {
		t.Errorf("same name: %v", err)
	}
	got, err := s.Characters().CharacterByID(ctx, 11)
	if err != nil || got.Lifecycle != account.LifecycleActive {
		t.Fatalf("by id %v %v", got, err)
	}
	if got, err := s.Characters().CharacterByRequest(ctx, 7, "c1"); err != nil || got.ID != 11 {
		t.Errorf("by request %v %v", got, err)
	}
	at := time.Unix(3_000, 0)
	if err := s.Characters().RecordLogin(ctx, 11, at); err != nil {
		t.Fatal(err)
	}
	list, err := s.Characters().CharactersByAccount(ctx, 7)
	if err != nil || len(list) != 1 || list[0].LastLoginAt == nil || !list[0].LastLoginAt.Equal(at) {
		t.Errorf("roster %v %v", list, err)
	}
}

func TestSessionsAndTickets(t *testing.T) {
	s := New(clock.NewFake(time.Unix(1_000, 0)))
	ss := s.Sessions()
	if err := ss.PutSession(ctx, "h1", account.SessionRecord{AccountID: 7, SessionVersion: 3}, 60_000); err != nil {
		t.Fatal(err)
	}
	if h, ok, _ := ss.CurrentSession(ctx, 7); !ok || h != "h1" {
		t.Errorf("current %q %v", h, ok)
	}
	if v, ok, _ := ss.CachedSessionVersion(ctx, 7); !ok || v != 3 {
		t.Errorf("version %d %v", v, ok)
	}
	if err := ss.PutTicket(ctx, "t1", account.TicketRecord{AccountID: 7, CharacterID: 11}, 60_000); err != nil {
		t.Fatal(err)
	}
	if r, ok, _ := ss.TakeTicket(ctx, "t1"); !ok || r.CharacterID != 11 {
		t.Errorf("take %v %v", r, ok)
	}
	if _, ok, _ := ss.TakeTicket(ctx, "t1"); ok {
		t.Error("a ticket is taken once")
	}
	if v, err := s.Limiter().CheckLogin(ctx, account.AuthKeys{}, 0); err != nil || v != account.VerdictAllowed {
		t.Errorf("limiter %v %v", v, err)
	}
}

func TestLeases(t *testing.T) {
	clk := clock.NewFake(time.Unix(1_000, 0))
	l := New(clk).Leases()
	if ok, err := l.AcquireLease(ctx, 11, 7, "a", time.Second); err != nil || !ok {
		t.Fatalf("acquire %v %v", ok, err)
	}
	if ok, _ := l.AcquireLease(ctx, 11, 7, "b", time.Second); ok {
		t.Error("another holder got a held lease")
	}
	if h, ok, _ := l.CharacterLease(ctx, 11); !ok || h != "a" {
		t.Errorf("character lease %q %v", h, ok)
	}
	if c, ok, _ := l.AccountLease(ctx, 7); !ok || c != 11 {
		t.Errorf("account lease %d %v", c, ok)
	}
	if err := l.ReleaseLease(ctx, 11, 7, "b"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := l.CharacterLease(ctx, 11); !ok {
		t.Error("a release by another holder freed the lease")
	}
	clk.Advance(2 * time.Second)
	if _, ok, _ := l.CharacterLease(ctx, 11); ok {
		t.Error("an expired lease is still held")
	}
	if ok, _ := l.RenewLease(ctx, 11, 7, "b", time.Second); !ok {
		t.Error("renew of an expired lease under a new holder")
	}
	if err := l.ReleaseLease(ctx, 11, 7, "b"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := l.AccountLease(ctx, 7); ok {
		t.Error("account lease after release")
	}
}

func TestWorldStateNewerWins(t *testing.T) {
	ws := New(clock.NewFake(time.Unix(1_000, 0))).WorldState()
	if _, found, err := ws.Load(ctx, 11); err != nil || found {
		t.Fatalf("empty load %v %v", found, err)
	}
	st := port.CharacterState{Character: 11, Map: "w01", PosXMM: 5, HP: 9, SnapshotUnixMs: 200,
		Cooldowns: []port.Cooldown{{Key: "qmj_a1", ExpiresUnixMs: 900}}}
	if ok, err := ws.Save(ctx, st); err != nil || !ok {
		t.Fatalf("save %v %v", ok, err)
	}
	older := st
	older.PosXMM, older.SnapshotUnixMs = 1, 100
	if ok, _ := ws.Save(ctx, older); ok {
		t.Error("an older snapshot overwrote a newer one")
	}
	got, found, _ := ws.Load(ctx, 11)
	if !found || got.PosXMM != 5 {
		t.Fatalf("load %v %v", got, found)
	}
	got.Cooldowns[0].Key = "changed"
	if again, _, _ := ws.Load(ctx, 11); again.Cooldowns[0].Key != "qmj_a1" {
		t.Error("a loaded state shares memory with the stored one")
	}
}

func TestAnnouncements(t *testing.T) {
	as := New(clock.NewFake(time.Unix(1_000, 0))).Announcements()
	r := announce.Record{ID: 1, Title: "t", Version: 1}
	if err := as.InsertAnnouncement(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Version = 2
	if err := as.UpdateAnnouncement(ctx, r, 5); !errors.Is(err, announce.ErrVersionConflict) {
		t.Errorf("stale update: %v", err)
	}
	if err := as.UpdateAnnouncement(ctx, r, 1); err != nil {
		t.Fatal(err)
	}
	list, err := as.ListAnnouncements(ctx)
	if err != nil || len(list) != 1 || list[0].Version != 2 {
		t.Errorf("list %v %v", list, err)
	}
}
