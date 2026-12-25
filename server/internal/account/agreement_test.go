package account

import (
	"context"
	"errors"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// testAgreement is the current agreement version of the test harness
// (testAgreementRules).
const testAgreement = 3

var testAgreementRules = AgreementRules{Version: testAgreement, DocumentKey: "loc.agreement.v3.body"}

// P2-B18: registration carries the accepted agreement version; a missing
// or stale version is refused with ACCOUNT_AGREEMENT_REQUIRED on the
// agreement_version field and creates nothing.
func TestRegisterRefusesMissingOrStaleAgreement(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	for _, v := range []uint32{0, testAgreement - 1, testAgreement + 1} {
		_, err := h.svc.Register(ctx, RegisterInput{AccountName: "player9", Password: testPw, AgreementVersion: v})
		var e *Error
		if !errors.As(err, &e) || e.Code != pb.ErrorCode_ERROR_CODE_ACCOUNT_AGREEMENT_REQUIRED || e.Field != "agreement_version" {
			t.Errorf("version %d: got %v, want ACCOUNT_AGREEMENT_REQUIRED on agreement_version", v, err)
		}
	}
	if _, err := h.accts.CredentialByIdentifier(ctx, MethodPwd, "player9"); !errors.Is(err, ErrNotFound) {
		t.Errorf("refused registration created an account: %v", err)
	}
}

// The account records the version it accepted and the time of acceptance
// (the registration time, from the platform clock).
func TestRegisterRecordsAcceptedAgreement(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	id, err := h.svc.Register(ctx, RegisterInput{AccountName: "player8", Password: testPw, AgreementVersion: testAgreement})
	if err != nil {
		t.Fatal(err)
	}
	a, err := h.accts.AccountByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if a.AgreementVersion != testAgreement || !a.AgreementAcceptedAt.Equal(h.clk.Now()) {
		t.Errorf("agreement %d at %v, want %d at %v", a.AgreementVersion, a.AgreementAcceptedAt, testAgreement, h.clk.Now())
	}
}

// Rate limits run first, as for every registration: a limited request is
// refused with the rate code even without an agreement version.
func TestRegisterRateLimitBeforeAgreement(t *testing.T) {
	h := newHarness(t)
	h.limiter.verdict = VerdictRegisterIPLimited
	_, err := h.svc.Register(context.Background(), RegisterInput{AccountName: "bobby", Password: testPw})
	if CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_REGISTER_IP_RATE_LIMITED {
		t.Errorf("got %v, want AUTH_REGISTER_IP_RATE_LIMITED", err)
	}
}

// The service needs a current agreement version (configuration).
func TestServiceNeedsAgreementVersion(t *testing.T) {
	if err := (AgreementRules{DocumentKey: "loc.a.b"}).Validate(); err == nil {
		t.Error("version 0 accepted")
	}
	if err := (AgreementRules{Version: 1}).Validate(); err == nil {
		t.Error("empty document key accepted")
	}
	if err := testAgreementRules.Validate(); err != nil {
		t.Error(err)
	}
}

// Agreement exposes the current version and document key for the
// pre-registration read.
func TestServiceAgreement(t *testing.T) {
	h := newHarness(t)
	if got := h.svc.Agreement(); got != testAgreementRules {
		t.Errorf("agreement %+v", got)
	}
}
