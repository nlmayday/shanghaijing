package account_test

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func (s *stack) loginOK(t *testing.T, name string) account.LoginResult {
	t.Helper()
	res, err := s.svc.Login(context.Background(), account.LoginInput{AccountName: name, Password: pw, DeviceID: "d-" + name, RemoteIP: "198.51.100.50"})
	if err != nil {
		t.Fatalf("login %s: %v", name, err)
	}
	return res
}

func (s *stack) character(t *testing.T, accountID, charID int64, name string) {
	t.Helper()
	now := s.clk.Now()
	err := s.db.CreateCharacter(context.Background(), account.Character{ID: charID, AccountID: accountID, ClassID: "qmj",
		DisplayName: name, CreateRequestID: name, CreatedAt: now, UpdatedAt: now}, name)
	if err != nil {
		t.Fatal(err)
	}
}

func (s *stack) principal(t *testing.T, token string) account.Principal {
	t.Helper()
	p, err := s.svc.Authenticate(context.Background(), token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	return p
}

// Login creates a Redis session with an expiry; the token resolves to the
// account and its session version until session.ttl_ms passes.
func TestSessionLifecycle(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	if err := s.register(t, "alice", "r", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	res := s.loginOK(t, "alice")
	p := s.principal(t, res.Session.Token)
	if p.AccountID != res.AccountID || p.SessionVersion != 0 {
		t.Errorf("principal %+v", p)
	}
	ttl, err := s.f.Redis.PTTL(ctx, s.f.Key("sess", account.HashKey(res.Session.Token))).Result()
	if err != nil || ttl <= 0 || ttl > 7*24*time.Hour {
		t.Errorf("session ttl %v (%v)", ttl, err)
	}
	_, err = s.svc.Authenticate(ctx, "not-a-token")
	wantCode(t, "malformed", err, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID)
	s.clk.Advance(7 * 24 * time.Hour)
	_, err = s.svc.Authenticate(ctx, res.Session.Token)
	wantCode(t, "expired", err, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID)
}

// A ticket works once, expires after ticket.ttl_ms, and another account's
// session cannot obtain one for this character.
func TestTicketIsOneTime(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	for _, n := range []string{"alice", "bobby"} {
		if err := s.register(t, n, "r-"+n, "198.51.100.1"); err != nil {
			t.Fatal(err)
		}
	}
	alice, bob := s.loginOK(t, "alice"), s.loginOK(t, "bobby")
	s.character(t, alice.AccountID, 501, "甲乙")
	pa := s.principal(t, alice.Session.Token)
	tk, err := s.svc.IssueTicket(ctx, pa, 501)
	if err != nil {
		t.Fatal(err)
	}
	if tk.ExpiresAtMs != s.clk.Now().UnixMilli()+sessionParams.TicketTTLMs || len(tk.Ticket) < 43 {
		t.Errorf("ticket %+v", tk)
	}
	claims, err := s.svc.RedeemTicket(ctx, tk.Ticket)
	if err != nil || claims.AccountID != alice.AccountID || claims.CharacterID != 501 {
		t.Fatalf("redeem %+v %v", claims, err)
	}
	_, err = s.svc.RedeemTicket(ctx, tk.Ticket)
	wantCode(t, "second use", err, pb.ErrorCode_ERROR_CODE_AUTH_TICKET_USED)
	_, err = s.svc.RedeemTicket(ctx, "")
	wantCode(t, "missing", err, pb.ErrorCode_ERROR_CODE_AUTH_TICKET_MISSING)
	_, err = s.svc.RedeemTicket(ctx, "garbage")
	wantCode(t, "invalid", err, pb.ErrorCode_ERROR_CODE_AUTH_TICKET_INVALID)

	tk2, err := s.svc.IssueTicket(ctx, pa, 501)
	if err != nil {
		t.Fatal(err)
	}
	s.clk.Advance(time.Duration(sessionParams.TicketTTLMs) * time.Millisecond)
	_, err = s.svc.RedeemTicket(ctx, tk2.Ticket)
	wantCode(t, "expired", err, pb.ErrorCode_ERROR_CODE_AUTH_TICKET_EXPIRED)

	_, err = s.svc.IssueTicket(ctx, s.principal(t, bob.Session.Token), 501)
	wantCode(t, "other account", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)
}

// Logout kills the session and its unused tickets immediately.
func TestLogoutKillsSessionAndTickets(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	if err := s.register(t, "alice", "r", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	res := s.loginOK(t, "alice")
	s.character(t, res.AccountID, 601, "丙丁")
	tk, err := s.svc.IssueTicket(ctx, s.principal(t, res.Session.Token), 601)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.db.AccountByID(ctx, res.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.svc.Logout(ctx, res.Session.Token); err != nil {
		t.Fatal(err)
	}
	// persist/README §5.2 and §6.3: logout bumps the session version, so
	// every older token of the account is dead too.
	if after, err := s.db.AccountByID(ctx, res.AccountID); err != nil || after.SessionVersion != before.SessionVersion+1 {
		t.Errorf("session version %d → %d (%v)", before.SessionVersion, after.SessionVersion, err)
	}
	_, err = s.svc.Authenticate(ctx, res.Session.Token)
	if c := account.CodeOf(err); c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID && c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED {
		t.Errorf("token after logout: %v", err)
	}
	if _, err := s.svc.RedeemTicket(ctx, tk.Ticket); err == nil {
		t.Error("ticket survived logout")
	}
	if err := s.svc.Logout(ctx, res.Session.Token); err != nil {
		t.Errorf("second logout: %v", err)
	}
}

// Revocation bumps the session version in PostgreSQL; old tokens and
// tickets are refused even when the session key itself survives.
func TestRevokeRejectsOldTokensAndTickets(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	if err := s.register(t, "alice", "r", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	res := s.loginOK(t, "alice")
	s.character(t, res.AccountID, 701, "戊己")
	tk, err := s.svc.IssueTicket(ctx, s.principal(t, res.Session.Token), 701)
	if err != nil {
		t.Fatal(err)
	}
	// Keep a copy of the session hash to prove the version check alone
	// rejects it.
	sessKey := s.f.Key("sess", account.HashKey(res.Session.Token))
	saved, err := s.f.Redis.HGetAll(ctx, sessKey).Result()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.svc.Revoke(ctx, res.AccountID); err != nil {
		t.Fatal(err)
	}
	var v int64
	if err := s.f.Pool.QueryRow(ctx, "SELECT session_version FROM accounts WHERE account_id = $1", res.AccountID).Scan(&v); err != nil || v != 1 {
		t.Errorf("db version %d (%v)", v, err)
	}
	if err := s.f.Redis.HSet(ctx, sessKey, saved).Err(); err != nil {
		t.Fatal(err)
	}
	_, err = s.svc.Authenticate(ctx, res.Session.Token)
	wantCode(t, "old token", err, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED)
	_, err = s.svc.RedeemTicket(ctx, tk.Ticket)
	wantCode(t, "old ticket", err, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED)
	// The cache is not the truth: with it gone the version reloads from
	// PostgreSQL and still refuses.
	if err := s.f.Redis.Del(ctx, s.f.Key("acct", itoa(res.AccountID), "sv")).Err(); err != nil {
		t.Fatal(err)
	}
	_, err = s.svc.Authenticate(ctx, res.Session.Token)
	wantCode(t, "old token after cache loss", err, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED)
	fresh := s.loginOK(t, "alice")
	if p := s.principal(t, fresh.Session.Token); p.SessionVersion != 1 {
		t.Errorf("new session version %d", p.SessionVersion)
	}
}

// After Redis loses everything, tokens are invalid, logging in again works
// and accounts and characters are untouched.
func TestRedisFlushOnlyLosesSessions(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	if err := s.register(t, "alice", "r", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	res := s.loginOK(t, "alice")
	s.character(t, res.AccountID, 801, "庚辛")
	s.flushPrefix(t)
	_, err := s.svc.Authenticate(ctx, res.Session.Token)
	wantCode(t, "token after flush", err, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID)
	again := s.loginOK(t, "alice")
	if again.AccountID != res.AccountID {
		t.Errorf("account changed %d → %d", res.AccountID, again.AccountID)
	}
	chars, err := s.db.CharactersByAccount(ctx, res.AccountID)
	if err != nil || len(chars) != 1 || chars[0].ID != 801 {
		t.Errorf("characters %+v %v", chars, err)
	}
	if _, err := s.svc.IssueTicket(ctx, s.principal(t, again.Session.Token), 801); err != nil {
		t.Errorf("ticket after re-login: %v", err)
	}
}
