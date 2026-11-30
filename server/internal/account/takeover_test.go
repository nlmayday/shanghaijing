package account

import (
	"context"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// onlineAccount registers alice, logs her in (session version 0) and puts
// her character 501 online under that session.
func onlineAccount(t *testing.T, h *harness) (int64, LoginResult) {
	t.Helper()
	id := registered(t, h, "alice")
	old, err := login(h, "alice", testPw)
	if err != nil || old.Outcome != LoginReady {
		t.Fatalf("first login %+v %v", old, err)
	}
	h.leases.hold(id, 501, Lease{Node: "n1", Conn: "c1", SessionVersion: 0})
	return id, old
}

// A login while a character of the account holds its online lease answers
// "old device still online" with a takeover token and no session; the old
// session is untouched until the takeover is confirmed.
func TestLoginWhileOnlineRequiresTakeover(t *testing.T) {
	h := newHarness(t)
	id, old := onlineAccount(t, h)
	res, err := login(h, "alice", testPw)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != LoginTakeoverRequired || res.Session.Token != "" || !wellFormed(res.Takeover.Token) ||
		res.Takeover.ExpiresAtMs != t0.UnixMilli()+testSession.TakeoverTTLMs || res.AccountID != id {
		t.Fatalf("result %+v", res)
	}
	rec, ok := h.sessions.takes[HashKey(res.Takeover.Token)]
	if !ok || rec.AccountID != id || rec.SessionVersion != 0 || rec.IssuedMs != t0.UnixMilli() || rec.DeviceHash == "" {
		t.Errorf("takeover record %+v %v", rec, ok)
	}
	if p, err := h.svc.Authenticate(context.Background(), old.Session.Token); err != nil || p.SessionVersion != 0 {
		t.Errorf("old session affected before confirmation: %+v %v", p, err)
	}
	if a, _ := h.accts.AccountByID(context.Background(), id); a.SessionVersion != 0 {
		t.Errorf("session version %d before confirmation", a.SessionVersion)
	}
	if n := len(h.ender.list()); n != 0 {
		t.Errorf("connections ended before confirmation: %d", n)
	}
}

// Confirming revokes the old session (version + 1): the old token and its
// unused ticket are refused (ISS-157④), the gateway is asked to end the
// older sessions' connections with OTHER_DEVICE, and the new session is
// issued only after that returned (the old character left and saved).
func TestConfirmTakeoverRevokesOldSession(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	id, old := onlineAccount(t, h)
	mine, _ := create(h, Principal{AccountID: id}, "青云", "qmj")
	oldP, _ := h.svc.Authenticate(ctx, old.Session.Token)
	oldTicket, err := h.svc.IssueTicket(ctx, oldP, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := login(h, "alice", testPw)
	var sessionsAtEnd int
	h.ender.onEnd = func(acct, _ int64) {
		h.sessions.mu.Lock()
		sessionsAtEnd = len(h.sessions.sess)
		h.sessions.mu.Unlock()
		h.leases.free(acct, 501) // the old character left and released the lease
	}
	sess, err := h.svc.ConfirmTakeover(ctx, res.Takeover.Token, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.svc.Authenticate(ctx, sess.Token)
	if err != nil || p.AccountID != id || p.SessionVersion != 1 {
		t.Fatalf("new session %+v %v", p, err)
	}
	if calls := h.ender.list(); len(calls) != 1 || calls[0] != (enderCall{id, 1, pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE}) {
		t.Errorf("ender calls %+v", calls)
	}
	if sessionsAtEnd != 0 {
		t.Errorf("%d sessions existed while the old connection was ending: the new one must come after", sessionsAtEnd)
	}
	_, err = h.svc.Authenticate(ctx, old.Session.Token)
	if c := CodeOf(err); c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID && c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED {
		t.Errorf("old token after takeover: %v", err)
	}
	_, err = h.svc.RedeemTicket(ctx, oldTicket.Ticket)
	if c := CodeOf(err); c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID && c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED {
		t.Errorf("old ticket after takeover: %v", err)
	}
	_, err = h.svc.ConfirmTakeover(ctx, res.Takeover.Token, true)
	wantErr(t, "token reused", err, pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED)
	if ev := h.events.named(EventSessionAuthenticated); len(ev) != 3 {
		t.Errorf("authenticated events %d, want register, login, takeover", len(ev))
	}
}

// Cancelling creates no session and leaves the old one running.
func TestCancelTakeover(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	id, old := onlineAccount(t, h)
	res, _ := login(h, "alice", testPw)
	sess, err := h.svc.ConfirmTakeover(ctx, res.Takeover.Token, false)
	if err != nil || sess.Token != "" {
		t.Fatalf("cancel %+v %v", sess, err)
	}
	if _, err := h.svc.Authenticate(ctx, old.Session.Token); err != nil {
		t.Errorf("old session after cancel: %v", err)
	}
	if a, _ := h.accts.AccountByID(ctx, id); a.SessionVersion != 0 || len(h.ender.list()) != 0 {
		t.Errorf("cancel changed version %d or ended connections %d", a.SessionVersion, len(h.ender.list()))
	}
	_, err = h.svc.ConfirmTakeover(ctx, res.Takeover.Token, true)
	wantErr(t, "confirm after cancel", err, pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED)
}

// A takeover token expires after takeover.ttl_ms; malformed and unknown
// tokens are expired too.
func TestTakeoverTokenExpires(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	onlineAccount(t, h)
	res, _ := login(h, "alice", testPw)
	h.clk.Advance(time.Duration(testSession.TakeoverTTLMs) * time.Millisecond)
	_, err := h.svc.ConfirmTakeover(ctx, res.Takeover.Token, true)
	wantErr(t, "expired", err, pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED)
	for _, tok := range []string{"", "junk", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		_, err := h.svc.ConfirmTakeover(ctx, tok, true)
		wantErr(t, "token "+tok, err, pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED)
	}
}

// Two new devices confirming at once: only one wins, the other's token is
// expired (compare-and-set on the version both tokens saw).
func TestConcurrentTakeoverOnlyOneWins(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	onlineAccount(t, h)
	a, _ := login(h, "alice", testPw)
	b, _ := login(h, "alice", testPw)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, tok := range []string{a.Takeover.Token, b.Takeover.Token} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = h.svc.ConfirmTakeover(ctx, tok, true)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED {
			t.Errorf("loser: %v", err)
		}
	}
	if ok != 1 {
		t.Errorf("%d confirmations succeeded, want 1 (%v)", ok, errs)
	}
}

// With nothing online a login is ready at once and supersedes the previous
// session (one authoritative session per account, 15 §2.2): the old token
// is refused and its handshaken connections are ended.
func TestLoginWithoutOnlineLeaseSupersedesSession(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	id := registered(t, h, "alice")
	first, _ := login(h, "alice", testPw)
	second, err := login(h, "alice", testPw)
	if err != nil || second.Outcome != LoginReady {
		t.Fatalf("second login %+v %v", second, err)
	}
	if p, err := h.svc.Authenticate(ctx, second.Session.Token); err != nil || p.SessionVersion != 1 {
		t.Errorf("new session %+v %v", p, err)
	}
	_, err = h.svc.Authenticate(ctx, first.Session.Token)
	if c := CodeOf(err); c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID && c != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED {
		t.Errorf("first token: %v", err)
	}
	if calls := h.ender.list(); len(calls) != 1 || calls[0].AccountID != id || calls[0].Version != 1 {
		t.Errorf("ender calls %+v", calls)
	}
}

// Selecting a character still leased by this same session (a dropped
// connection not yet detected) answers a ticket directly: no confirmation,
// no waiting (DEC-2026-118⑤). A lease left by a superseded session is
// cleared through the gateway first; if it is still held the answer is
// AUTH_CHARACTER_SETTLING (retry), never a second takeover prompt.
func TestSelectWhileLeased(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	mine, _ := create(h, alicePrincipal, "青云", "qmj")
	other, _ := create(h, alicePrincipal, "白鹤", "qmj")
	p := Principal{AccountID: 1, SessionVersion: 4}

	h.leases.hold(1, mine.ID, Lease{Node: "n1", Conn: "c7", SessionVersion: 4})
	if tk, err := h.svc.SelectCharacter(ctx, p, mine.ID); err != nil || tk.Ticket == "" {
		t.Errorf("reconnect in the same session: %+v %v", tk, err)
	}
	if tk, err := h.svc.SelectCharacter(ctx, p, other.ID); err != nil || tk.Ticket == "" {
		t.Errorf("another character while this session's is leased: %+v %v", tk, err)
	}
	if n := len(h.ender.list()); n != 0 {
		t.Errorf("same session ended connections %d times", n)
	}

	h.leases.hold(1, mine.ID, Lease{Node: "n1", Conn: "c7", SessionVersion: 3})
	_, err := h.svc.SelectCharacter(ctx, p, mine.ID)
	wantErr(t, "superseded session still leaving", err, pb.ErrorCode_ERROR_CODE_AUTH_CHARACTER_SETTLING)
	if calls := h.ender.list(); len(calls) != 1 || calls[0] != (enderCall{1, 4, pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE}) {
		t.Errorf("ender calls %+v", calls)
	}
	_, err = h.svc.SelectCharacter(ctx, p, other.ID)
	wantErr(t, "other character, superseded session leaving", err, pb.ErrorCode_ERROR_CODE_AUTH_CHARACTER_SETTLING)

	h.ender.onEnd = func(acct, _ int64) { h.leases.free(acct, mine.ID) }
	if tk, err := h.svc.SelectCharacter(ctx, p, mine.ID); err != nil || tk.Ticket == "" {
		t.Errorf("after the superseded session left: %+v %v", tk, err)
	}
}
