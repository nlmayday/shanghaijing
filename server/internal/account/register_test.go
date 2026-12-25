package account

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

const testPw = "Zq7-hunter-Pw"

// After registration only an Argon2id PHC string (with parameters and salt)
// is stored; the plain password is nowhere.
func TestRegisterStoresOnlyArgon2idHash(t *testing.T) {
	h := newHarness(t)
	acctID, err := h.svc.Register(context.Background(), RegisterInput{AgreementVersion: testAgreement, RequestID: "r1", AccountName: "Alice_01", Password: testPw})
	if err != nil {
		t.Fatal(err)
	}
	cred, err := h.accts.CredentialByIdentifier(context.Background(), MethodPwd, "alice_01")
	if err != nil {
		t.Fatalf("identifier must be stored lower-case: %v", err)
	}
	if cred.AccountID != acctID {
		t.Errorf("credential account %d, want %d", cred.AccountID, acctID)
	}
	if !strings.HasPrefix(cred.SecretHash, "$argon2id$v=19$m=64,t=1,p=1$") || strings.Contains(cred.SecretHash, testPw) {
		t.Errorf("stored hash %q", cred.SecretHash)
	}
	if ok, err := VerifyPassword(testPw, cred.SecretHash); err != nil || !ok {
		t.Errorf("verify: %v %v", ok, err)
	}
	if ok, _ := VerifyPassword(testPw+"x", cred.SecretHash); ok {
		t.Error("wrong password verified")
	}
	a, _ := h.accts.AccountByID(context.Background(), acctID)
	if a.RealnameState != RealnameUnverified {
		t.Errorf("realname %q", a.RealnameState)
	}
}

// The same password hashes differently each time (fresh salt).
func TestSamePasswordHashesDiffer(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	for _, n := range []string{"user_one", "user_two"} {
		if _, err := h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, AccountName: n, Password: testPw}); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := h.accts.CredentialByIdentifier(ctx, MethodPwd, "user_one")
	b, _ := h.accts.CredentialByIdentifier(ctx, MethodPwd, "user_two")
	if a.SecretHash == "" || a.SecretHash == b.SecretHash {
		t.Errorf("hashes %q %q", a.SecretHash, b.SecretHash)
	}
}

// Verification uses the parameters inside the hash string, so a hash made
// with older parameters still verifies after configuration changes.
func TestVerifyUsesParametersInHash(t *testing.T) {
	old := Argon2Params{MemoryKiB: 32, Time: 2, Threads: 2, SaltBytes: 16, KeyBytes: 16}
	phc, err := HashPassword(testPw, old, strings.NewReader(strings.Repeat("s", 16)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(phc, "$argon2id$v=19$m=32,t=2,p=2$") {
		t.Fatalf("phc %q", phc)
	}
	if ok, err := VerifyPassword(testPw, phc); err != nil || !ok {
		t.Errorf("verify %v %v", ok, err)
	}
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=32,t=2,p=2$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaA", "$argon2id$v=19$m=x$a$b"} {
		if _, err := VerifyPassword(testPw, bad); !errors.Is(err, ErrBadHash) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := HashPassword("x", Argon2Params{Time: 1, Threads: 1, MemoryKiB: 64, SaltBytes: 8, KeyBytes: 32}, strings.NewReader("")); err == nil {
		t.Error("short salt accepted")
	}
}

// Name and password length and charset violations are refused with
// field-level codes.
func TestRegisterFieldValidation(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name, pw string
		code     pb.ErrorCode
		field    string
	}{
		{"abc", testPw, pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_LENGTH, "account_name"},
		{strings.Repeat("a", 21), testPw, pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_LENGTH, "account_name"},
		{"bad name", testPw, pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_CHARSET, "account_name"},
		{"名字名字", testPw, pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_CHARSET, "account_name"},
		{"gooduser", "short7!", pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_LENGTH, "password"},
		{"gooduser", strings.Repeat("p", 65), pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_LENGTH, "password"},
		{"gooduser", "has\ttab 123", pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_CHARSET, "password"},
		{"gooduser", "密码密码密码密码", pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_CHARSET, "password"},
	}
	for _, c := range cases {
		_, err := h.svc.Register(context.Background(), RegisterInput{AgreementVersion: testAgreement, AccountName: c.name, Password: c.pw})
		var e *Error
		if !errors.As(err, &e) || e.Code != c.code || e.Field != c.field {
			t.Errorf("%q/%q: got %v, want %s on %s", c.name, c.pw, err, c.code, c.field)
		}
	}
}

// A taken name (case-insensitive) is refused.
func TestRegisterDuplicateName(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, AccountName: "player1", Password: testPw}); err != nil {
		t.Fatal(err)
	}
	_, err := h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, AccountName: "PLAYER1", Password: testPw})
	if CodeOf(err) != pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_TAKEN {
		t.Errorf("duplicate: %v", err)
	}
}

// The password never appears in the logs; registration emits
// account.session.authenticated with new_account=true.
func TestRegisterLogsNoPasswordAndEmitsEvent(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, RequestID: "req-9", AccountName: "player2", Password: testPw}); err != nil {
		t.Fatal(err)
	}
	_, _ = h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, AccountName: "player2", Password: testPw})
	_, _ = h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, AccountName: "x", Password: testPw})
	if h.logs.Len() == 0 {
		t.Error("nothing logged")
	}
	if strings.Contains(h.logs.String(), testPw) {
		t.Error("password found in logs")
	}
	ev := h.events.named(EventSessionAuthenticated)
	if len(ev) != 1 || ev[0].Fields["new_account"] != true || ev[0].DedupKey != "req-9" {
		t.Errorf("events %+v", ev)
	}
}

// The pass-through refuses formal environments and logs loudly in dev and
// test; it answers "skipped" and never claims a verification.
func TestDevPassthroughOnlyInDevAndTest(t *testing.T) {
	ctx := context.Background()
	for _, env := range []Environment{EnvStaging, EnvProduction, ""} {
		var buf bytes.Buffer
		rn, err := NewDevPassthrough(ctx, env, log.New(&buf, slog.LevelDebug))
		if !errors.Is(err, ErrPassthroughInFormalEnv) || rn != nil {
			t.Errorf("%q: assembled (%v)", env, err)
		}
	}
	for _, env := range []Environment{EnvDev, EnvTest} {
		var buf bytes.Buffer
		rn, err := NewDevPassthrough(ctx, env, log.New(&buf, slog.LevelDebug))
		if err != nil {
			t.Fatalf("%s: %v", env, err)
		}
		if !strings.Contains(buf.String(), "REAL-NAME CHECK BYPASSED") || !strings.Contains(buf.String(), `"level":"WARN"`) {
			t.Errorf("%s: startup log %q", env, buf.String())
		}
		if r, err := rn.Check(ctx, 1); err != nil || r != RealNameSkippedDev {
			t.Errorf("%s: check %v %v", env, r, err)
		}
	}
	if _, err := ParseEnvironment("prod"); err == nil {
		t.Error("unknown environment accepted")
	}
	if e, err := ParseEnvironment("production"); err != nil || !e.Formal() {
		t.Errorf("production %v %v", e, err)
	}
}

// The service refuses to start without a real-name checker or with an
// unsound Argon2 configuration.
func TestNewServiceRejectsBadConfig(t *testing.T) {
	h := newHarness(t)
	good := h.svc.cfg
	bad := []Config{
		{Env: EnvTest, Argon2: good.Argon2, Policy: good.Policy},
		{Env: EnvTest, Argon2: Argon2Params{}, Policy: good.Policy, RealName: good.RealName},
		{Env: EnvTest, Argon2: good.Argon2, Policy: CredentialPolicy{}, RealName: good.RealName},
	}
	for i, c := range bad {
		if _, err := NewService(c, h.svc.d); err == nil {
			t.Errorf("config %d accepted", i)
		}
	}
}
