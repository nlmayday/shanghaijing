package account

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// fakeLimiter answers fixed verdicts and records failures.
type fakeLimiter struct {
	mu       sync.Mutex
	verdict  Verdict
	err      error
	failures []string
}

func (f *fakeLimiter) CheckLogin(context.Context, AuthKeys, int64) (Verdict, error) {
	return f.verdict, f.err
}

func (f *fakeLimiter) RecordLoginFailure(_ context.Context, loginHash, _ string, _ int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = append(f.failures, loginHash)
	return false, f.err
}

func (f *fakeLimiter) CheckRegister(context.Context, AuthKeys, string, int64) (Verdict, error) {
	return f.verdict, f.err
}

func registered(t *testing.T, h *harness, name string) int64 {
	t.Helper()
	id, err := h.svc.Register(context.Background(), RegisterInput{AgreementVersion: testAgreement, AccountName: name, Password: testPw, DeviceID: "d", RemoteIP: "203.0.113.1"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func login(h *harness, name, pw string) (LoginResult, error) {
	return h.svc.Login(context.Background(), LoginInput{AccountName: name, Password: pw, DeviceID: "d", RemoteIP: "203.0.113.1"})
}

// The right password logs in and returns a session token bound to the
// account's session version, expiring after session.ttl_ms.
func TestLoginReturnsSession(t *testing.T) {
	h := newHarness(t)
	id := registered(t, h, "alice")
	res, err := login(h, "ALICE", testPw)
	if err != nil {
		t.Fatal(err)
	}
	if res.AccountID != id || len(res.Session.Token) < 43 || res.Session.ExpiresAtMs != t0.UnixMilli()+testSession.SessionTTLMs {
		t.Errorf("result %+v", res)
	}
	rec, ok := h.sessions.sess[HashKey(res.Session.Token)]
	if !ok || rec.AccountID != id || rec.SessionVersion != 0 || rec.CreatedMs != t0.UnixMilli() {
		t.Errorf("stored session %+v %v", rec, ok)
	}
	if res.RealName != RealNameSkippedDev {
		t.Errorf("real name %v", res.RealName)
	}
	if strings.Contains(h.logs.String(), res.Session.Token) || strings.Contains(h.logs.String(), testPw) {
		t.Error("token or password logged")
	}
	ev := h.events.named(EventSessionAuthenticated)
	if len(ev) != 2 || ev[1].Fields["new_account"] != false || ev[1].Fields["risk_result"] != riskAllow {
		t.Errorf("events %+v", ev)
	}
}

// A wrong password and an unknown account give the same code, both count
// as failures, and an unknown account still costs one Argon2id computation
// with the configured parameters.
func TestLoginFailuresAreIndistinguishable(t *testing.T) {
	h := newHarness(t)
	registered(t, h, "alice")
	var verified []string
	h.svc.verify = func(pw, phc string) (bool, error) {
		verified = append(verified, phc)
		return VerifyPassword(pw, phc)
	}
	_, errWrong := login(h, "alice", testPw+"x")
	_, errUnknown := login(h, "nobody", testPw)
	for _, err := range []error{errWrong, errUnknown} {
		if CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS {
			t.Errorf("code %v", err)
		}
	}
	if len(verified) != 2 || !strings.HasPrefix(verified[1], "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Errorf("verifications %q", verified)
	}
	if len(h.limiter.failures) != 2 || h.limiter.failures[1] != HashKey(MethodPwd, "nobody") {
		t.Errorf("failures %v", h.limiter.failures)
	}
}

// Rate verdicts map to their own codes; a locked account is refused before
// the password is checked.
func TestLoginRateVerdicts(t *testing.T) {
	h := newHarness(t)
	registered(t, h, "alice")
	cases := map[Verdict]pb.ErrorCode{
		VerdictIPLimited:     pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED,
		VerdictDeviceLimited: pb.ErrorCode_ERROR_CODE_AUTH_DEVICE_RATE_LIMITED,
		VerdictAccountLocked: pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_LOCKED,
	}
	for v, code := range cases {
		h.limiter.verdict = v
		if _, err := login(h, "alice", testPw); CodeOf(err) != code {
			t.Errorf("verdict %d: %v", v, err)
		}
	}
	h.limiter.verdict = VerdictRegisterIPLimited
	if _, err := h.svc.Register(context.Background(), RegisterInput{AgreementVersion: testAgreement, AccountName: "bobby", Password: testPw}); CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_REGISTER_IP_RATE_LIMITED {
		t.Errorf("register limited: %v", err)
	}
}

// Frozen and banned accounts get the frozen code.
func TestLoginFrozenAccount(t *testing.T) {
	h := newHarness(t)
	id := registered(t, h, "alice")
	for _, st := range []string{StatusFrozen, StatusBanned} {
		a := h.accts.accts[id]
		a.Status = st
		h.accts.accts[id] = a
		if _, err := login(h, "alice", testPw); CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_FROZEN {
			t.Errorf("%s: %v", st, err)
		}
	}
}

// When Redis is unavailable login fails with UNAVAILABLE and never lets the
// request through.
func TestLoginFailsClosedWithoutRedis(t *testing.T) {
	h := newHarness(t)
	registered(t, h, "alice")
	h.limiter.err = errors.New("dial tcp: connection refused")
	if _, err := login(h, "alice", testPw); CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("limiter down: %v", err)
	}
	if _, err := h.svc.Register(context.Background(), RegisterInput{AgreementVersion: testAgreement, AccountName: "bobby", Password: testPw}); CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("register with limiter down: %v", err)
	}
	h.limiter.err = nil
	h.sessions.err = errors.New("redis: connection pool timeout")
	if _, err := login(h, "alice", testPw); CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("sessions down: %v", err)
	}
}

// ConfirmTakeover has no confirmation records before P1-B10: every token
// is expired.
func TestConfirmTakeoverWithoutRecord(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.ConfirmTakeover(context.Background(), "anything", true); CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED {
		t.Errorf("confirm: %v", err)
	}
}
