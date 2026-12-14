package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// ISS-285（总指挥 2026-12-10）：世界按 character_id 查测试标记：角色的账号，再经
// accountdb.Store.IsTestAccount。测试账号的角色为真，正式账号的为假，角色不存在是错误（不当作正式）。
func TestCharacterTestMarksOnDevStores(t *testing.T) {
	st := persisttest.New(t)
	ctx := context.Background()
	at := time.Now().Add(-time.Minute).Truncate(time.Millisecond).UTC()
	db := accountdb.New(st.Pool)
	for _, a := range []struct {
		acct, char int64
		test       bool
		name       string
	}{{7, 701, true, "bot_alice"}, {8, 801, false, "bob"}} {
		if err := db.CreateAccount(ctx, account.Account{ID: a.acct, AuthState: account.AuthAuthenticated, IsTest: a.test,
			CreatedAt: at, UpdatedAt: at}, account.Credential{ID: 1000 + a.acct, AccountID: a.acct, Method: account.MethodPwd,
			Identifier: a.name, SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: at, UpdatedAt: at}); err != nil {
			t.Fatal(err)
		}
		if err := db.CreateCharacter(ctx, account.Character{ID: a.char, AccountID: a.acct, ClassID: "qmj",
			DisplayName: a.name, Appearance: map[string]string{"preset_id": "p1"}, CreateRequestID: a.name, CreatedAt: at,
			UpdatedAt: at}, a.name); err != nil {
			t.Fatal(err)
		}
	}
	m := characterTestMarks{store: db}
	if test, err := m.TestCharacter(ctx, 701); err != nil || !test {
		t.Fatalf("test account's character: %v %v", test, err)
	}
	if test, err := m.TestCharacter(ctx, 801); err != nil || test {
		t.Fatalf("formal account's character: %v %v", test, err)
	}
	if _, err := m.TestCharacter(ctx, 999); !errors.Is(err, account.ErrNotFound) {
		t.Fatalf("missing character: %v, want ErrNotFound", err)
	}
}
