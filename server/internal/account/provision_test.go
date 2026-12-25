package account

import (
	"context"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// DEC-2026-142①: bot accounts are created without touching the per-IP
// registration limiter, stored like any account (Argon2id hash only), and
// can log in with the password.
func TestProvisionBotBypassesRegisterLimit(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.limiter.verdict = VerdictRegisterIPLimited // a real Register would be refused
	acctID, created, err := h.svc.ProvisionBot(ctx, ProvisionBotInput{RequestID: "p1", AccountName: "bot_a_000", Password: testPw})
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if !created || acctID == 0 {
		t.Fatalf("created=%v id=%d", created, acctID)
	}
	cred, err := h.accts.CredentialByIdentifier(ctx, MethodPwd, "bot_a_000")
	if err != nil || cred.AccountID != acctID {
		t.Fatalf("credential: %+v %v", cred, err)
	}
	if ok, _ := VerifyPassword(testPw, cred.SecretHash); !ok {
		t.Error("stored hash does not verify the password")
	}
}

// A name that already exists is a success with created=false (retry after
// an interrupted batch) and returns the same account.
func TestProvisionBotIsIdempotent(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	first, _, err := h.svc.ProvisionBot(ctx, ProvisionBotInput{AccountName: "bot_b_001", Password: testPw})
	if err != nil {
		t.Fatal(err)
	}
	again, created, err := h.svc.ProvisionBot(ctx, ProvisionBotInput{AccountName: "bot_b_001", Password: testPw})
	if err != nil || created || again != first {
		t.Errorf("again: id=%d created=%v err=%v (first %d)", again, created, err, first)
	}
}

// Only bot_ names are accepted: the prefix is the test marker, and this
// entry point must not mint ordinary accounts.
func TestProvisionBotRequiresPrefix(t *testing.T) {
	h := newHarness(t)
	_, _, err := h.svc.ProvisionBot(context.Background(), ProvisionBotInput{AccountName: "alice_01", Password: testPw})
	if CodeOf(err) != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("code %v err %v", CodeOf(err), err)
	}
	if _, e := h.accts.CredentialByIdentifier(context.Background(), MethodPwd, "alice_01"); e == nil {
		t.Error("account was created")
	}
}

// The password still goes through the credential policy.
func TestProvisionBotChecksPassword(t *testing.T) {
	h := newHarness(t)
	_, _, err := h.svc.ProvisionBot(context.Background(), ProvisionBotInput{AccountName: "bot_c_002", Password: "x"})
	if err == nil {
		t.Fatal("weak password accepted")
	}
}

// Formal environments (staging, production) refuse inside the account
// service too, independent of how the GM port was assembled.
func TestProvisionBotRefusedInFormalEnvironments(t *testing.T) {
	for _, env := range []Environment{EnvStaging, EnvProduction} {
		h := newHarness(t)
		logger := log.Discard()
		rn, err := NewDevPassthrough(context.Background(), EnvTest, logger)
		if err != nil {
			t.Fatal(err)
		}
		svc, err := NewService(Config{Env: env, Argon2: testArgon2, Policy: testPolicy, RealName: rn, Session: testSession, Characters: testRules, Agreement: testAgreementRules,
			HashConcurrency: 4, HashWait: time.Second},
			Deps{Accounts: h.accts, Characters: h.chars, Limiter: h.limiter, Sessions: h.sessions, Leases: h.leases, Connections: h.ender,
				IDs: id.NewSequence(1), Clock: clock.NewFake(t0), Log: logger})
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = svc.ProvisionBot(context.Background(), ProvisionBotInput{AccountName: "bot_d_003", Password: testPw})
		if CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED {
			t.Errorf("%s: code %v err %v", env, CodeOf(err), err)
		}
	}
}
