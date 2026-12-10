package gateway

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// P2-B17 测试先行“登录与进入世界带 is_test”：账号与角色在开发机 PostgreSQL 上，网关进入世界时经
// accountdb.Store.IsTestAccount 读 accounts.is_test 填进 port.Profile.IsTest：测试账号为真，正式
// 账号为假。
func TestEnterWorldIsTestOnDevStores(t *testing.T) {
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
	sessions := &fakeSessions{}
	tickets := &fakeTickets{claims: map[string]account.TicketClaims{
		"test": {AccountID: 7, CharacterID: 701, SessionVersion: 1}, "formal": {AccountID: 8, CharacterID: 801, SessionVersion: 1}}}
	g, err := New(Config{AllowedOrigins: []string{testOrigin}, Net: testNet, SendQueue: 8, WriteTimeout: 2 * time.Second,
		CorrectionThreshold: testCorrection, AntiCheat: testAntiCheat, NodeID: "node-1"},
		Deps{Tickets: tickets, Router: newFakeRouter(), Sessions: sessions, Leases: &fakeLeases{log: &callLog{}, holders: map[int64]string{}},
			Characters: db, TestAccounts: db, Telemetry: telemetry.Nop{}, Clock: clock.NewFake(at),
			Log: log.New(io.Discard, slog.LevelError)})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	f := &fixture{g: g, addr: strings.TrimPrefix(srv.URL, "http://")}
	for i, ticket := range []string{"test", "formal"} {
		c, _ := f.handshaken(t, ticket)
		c.sendEnvelope(enterEnv(2))
		if e := c.readEnvelope(); e.GetWorldSnapshot() == nil {
			t.Fatalf("%s: enter world answered %v", ticket, e)
		}
		j := sessions.joinCalls()
		if len(j) != i+1 || j[i].Profile.IsTest != (ticket == "test") {
			t.Fatalf("%s: joins %+v", ticket, j)
		}
	}
}
