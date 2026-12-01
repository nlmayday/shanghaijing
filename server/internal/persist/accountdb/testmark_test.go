package accountdb

import (
	"context"
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/eligibility"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// The store is the reader asset eligibility (and later market, trade, mail)
// depends on.
var _ eligibility.TestAccounts = (*Store)(nil)

// P2-B17: CreateAccount stores the test mark it is given (only the bot path
// sets it), IsTestAccount reads it back, and a missing account is
// ErrNotFound rather than "not a test account".
func TestIsTestAccount(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	newAccount(t, s, 1, "alice")
	bot := account.Account{ID: 2, AuthState: account.AuthAuthenticated, IsTest: true, CreatedAt: t0, UpdatedAt: t0}
	cred := account.Credential{ID: 1002, AccountID: 2, Method: account.MethodPwd, Identifier: "bot_x_001",
		SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: t0, UpdatedAt: t0}
	if err := s.CreateAccount(ctx, bot, cred); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]bool{1: false, 2: true} {
		got, err := s.IsTestAccount(ctx, id)
		if err != nil || got != want {
			t.Errorf("account %d: is_test %v (%v), want %v", id, got, err, want)
		}
	}
	if _, err := s.IsTestAccount(ctx, 99); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("missing account: %v, want ErrNotFound", err)
	}
}
