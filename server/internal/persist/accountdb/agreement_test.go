package accountdb

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B18: CreateAccount stores the accepted agreement version and time in
// the account row (00051); AccountByID reads them back. An account created
// without one (bot accounts) keeps both columns empty.
func TestCreateAccountStoresAgreement(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	accepted := t0.Add(time.Minute)
	a := account.Account{ID: 1, AuthState: account.AuthAuthenticated, AgreementVersion: 4, AgreementAcceptedAt: accepted,
		CreatedAt: t0, UpdatedAt: t0}
	c := account.Credential{ID: 1001, AccountID: 1, Method: account.MethodPwd, Identifier: "alice",
		SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: t0, UpdatedAt: t0}
	if err := s.CreateAccount(ctx, a, c); err != nil {
		t.Fatal(err)
	}
	got, err := s.AccountByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.AgreementVersion != 4 || !got.AgreementAcceptedAt.Equal(accepted) {
		t.Errorf("agreement %d at %v", got.AgreementVersion, got.AgreementAcceptedAt)
	}
	newAccount(t, s, 2, "bot_x")
	var version *int
	var at *time.Time
	if err := f.Pool.QueryRow(ctx, `SELECT agreement_version, agreement_accepted_at FROM accounts WHERE account_id = 2`).
		Scan(&version, &at); err != nil {
		t.Fatal(err)
	}
	if version != nil || at != nil {
		t.Errorf("account without agreement stored %v %v", version, at)
	}
}
