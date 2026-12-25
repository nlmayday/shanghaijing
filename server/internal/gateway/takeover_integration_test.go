package gateway

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/authredis"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

const devPw = "Zq7-hunter-Pw"

// devStack is the account service and the gateway wired as cmd will wire
// them, on the dev PostgreSQL and Redis; the world is the storeSessions
// double until P1-A16 lands.
type devStack struct {
	*fixture
	svc    *account.Service
	db     *accountdb.Store
	rs     *authredis.Store
	states port.StateStore
}

func newDevStack(t *testing.T) *devStack {
	t.Helper()
	st := persisttest.New(t)
	ctx := context.Background()
	logger := log.New(io.Discard, slog.LevelError)
	clk := clock.NewFake(time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC))
	rn, err := account.NewDevPassthrough(ctx, account.EnvTest, logger)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := id.NewSnowflake(clk, 1, id.DefaultEpoch)
	if err != nil {
		t.Fatal(err)
	}
	ds := &devStack{db: accountdb.New(st.Pool), states: persist.NewWorldStateStore(st.Pool, clk),
		rs: authredis.New(st.Redis, st.Prefix, bind.AuthRate{
			AccountFailWindow: 900000, AccountFailCount: 5, AccountLockout: 900000,
			Device: bind.RateDimension{Window: 60000, Count: 100, Burst: 100},
			IP:     bind.RateDimension{Window: 60000, Count: 100, Burst: 100}, IPRegisterWindow: 3600000, IPRegisterCount: 10})}
	var gw *Gateway
	ender := account.ConnectionEnderFunc(func(ctx context.Context, a, v int64, r pb.TakeoverReason) error {
		return gw.EndOlderSessions(ctx, a, v, r)
	})
	ds.svc, err = account.NewService(account.Config{Env: account.EnvTest,
		Argon2:   account.Argon2Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltBytes: 16, KeyBytes: 32},
		Policy:   account.CredentialPolicy{NameMinChars: 4, NameMaxChars: 20, PasswordMinChars: 8, PasswordMaxChars: 64},
		RealName: rn, Session: account.SessionParams{SessionTTLMs: 604800000, TicketTTLMs: 60000, TakeoverTTLMs: 120000},
		Characters: account.CharacterRules{Names: account.NameRules{MinChars: 2, MaxChars: 8, Normalization: "NFKC",
			AllowedScripts: []string{"HAN"}}, SlotCount: 4, Classes: map[string]bool{"qmj": true}, InitialNode: 1, SpawnMap: "w01"},
		HashConcurrency: 8, HashWait: 10 * time.Second,
		Agreement: account.AgreementRules{Version: 1, DocumentKey: "loc.agreement.v1.body"},
	}, account.Deps{Accounts: ds.db, Characters: ds.db, Limiter: ds.rs, Sessions: ds.rs, Leases: ds.rs,
		Connections: ender, IDs: ids, Clock: clk, Log: logger})
	if err != nil {
		t.Fatal(err)
	}
	gw, err = New(Config{AllowedOrigins: []string{testOrigin}, Net: testNet, SendQueue: 64, WriteTimeout: 2 * time.Second,
		CorrectionThreshold: testCorrection, AntiCheat: testAntiCheat, NodeID: "node-1"},
		Deps{Tickets: ds.svc, Router: newFakeRouter(), Sessions: &storeSessions{store: ds.states}, Leases: ds.rs,
			Characters: ds.db, TestAccounts: ds.db, Telemetry: telemetry.Nop{}, Clock: clk, Log: logger})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(gw)
	t.Cleanup(srv.Close)
	ds.fixture = &fixture{g: gw, addr: strings.TrimPrefix(srv.URL, "http://")}
	return ds
}

func (ds *devStack) login(t *testing.T, device string) account.LoginResult {
	t.Helper()
	res, err := ds.svc.Login(context.Background(), account.LoginInput{AccountName: "alice", Password: devPw,
		DeviceID: device, RemoteIP: "198.51.100.7"})
	if err != nil {
		t.Fatalf("login from %s: %v", device, err)
	}
	return res
}

// enter selects the character with a session token and enters the world
// through the gateway, returning the client and the snapshot.
func (ds *devStack) enter(t *testing.T, token string, characterID int64) (*wsClient, *pb.WorldSnapshot) {
	t.Helper()
	ctx := context.Background()
	p, err := ds.svc.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	tk, err := ds.svc.SelectCharacter(ctx, p, characterID)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	c, _ := ds.handshaken(t, tk.Ticket)
	c.sendEnvelope(enterEnv(2))
	snap := c.readEnvelope().GetWorldSnapshot()
	if snap == nil {
		t.Fatal("no snapshot")
	}
	return c, snap
}

// seed registers alice with character 701 whose saved position is x 4321.
func (ds *devStack) seed(t *testing.T) int64 {
	t.Helper()
	ctx := context.Background()
	acct, err := ds.svc.Register(ctx, account.RegisterInput{RequestID: "r1", AccountName: "alice", Password: devPw, AgreementVersion: 1,
		DeviceID: "dev-a", RemoteIP: "198.51.100.7"})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if err := ds.db.CreateCharacter(ctx, account.Character{ID: 701, AccountID: acct, ClassID: "qmj", DisplayName: "青云",
		Appearance: map[string]string{"preset_id": "p1"}, CreateRequestID: "c1", CreatedAt: at, UpdatedAt: at}, "青云"); err != nil {
		t.Fatal(err)
	}
	if _, err := ds.states.Save(ctx, port.CharacterState{Character: 701, Map: "w01", PosXMM: 4321, PosYMM: 1234,
		HP: 800, MP: 200, SnapshotUnixMs: at.UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	return acct
}

// Takeover end to end on the dev stores: device A is in the world; a login
// from B asks for confirmation and leaves A alone; cancelling changes
// nothing; two devices confirming at once, only one wins; the winner's
// session exists only after A got SessionTakenOver, its character left
// with a final save and the lease was released; A's token is refused
// (ISS-157④); the winner enters with the latest world state.
func TestTakeoverOnDevStores(t *testing.T) {
	ds := newDevStack(t)
	ctx := context.Background()
	ds.seed(t)
	a := ds.login(t, "dev-a")
	ca, snap := ds.enter(t, a.Session.Token, 701)
	if snap.GetSelf().GetPosition().GetXMm() != 4321 {
		t.Fatalf("first snapshot %v", snap)
	}

	b := ds.login(t, "dev-b")
	if b.Outcome != account.LoginTakeoverRequired || b.Session.Token != "" || b.Takeover.Token == "" {
		t.Fatalf("login while online %+v", b)
	}
	if _, err := ds.svc.ConfirmTakeover(ctx, b.Takeover.Token, false); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	barrier(t, ca, 3) // A is untouched
	if _, err := ds.svc.Authenticate(ctx, a.Session.Token); err != nil {
		t.Fatalf("A's token before confirmation: %v", err)
	}

	d, e := ds.login(t, "dev-d"), ds.login(t, "dev-e")
	var wg sync.WaitGroup
	sessions := make([]account.IssuedSession, 2)
	errs := make([]error, 2)
	for i, tok := range []string{d.Takeover.Token, e.Takeover.Token} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sessions[i], errs[i] = ds.svc.ConfirmTakeover(ctx, tok, true)
		}()
	}
	notice := readUntil(t, ca, func(env *pb.Envelope) bool { return env.GetSessionTakenOver() != nil })
	if notice.GetSessionTakenOver().GetReason() != pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE {
		t.Errorf("notice %v", notice)
	}
	ca.expectClosed()
	wg.Wait()
	var winner string
	for i, err := range errs {
		switch {
		case err == nil:
			winner = sessions[i].Token
		case account.CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED:
			t.Errorf("loser: %v", err)
		}
	}
	if winner == "" || (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("confirmations %v, want exactly one success", errs)
	}
	if _, held, err := ds.rs.CharacterLease(ctx, 701); err != nil || held {
		t.Errorf("old lease held %v (%v) when the new session was issued", held, err)
	}
	if got, _, err := ds.states.Load(ctx, 701); err != nil || got.PosXMM != 4322 {
		t.Errorf("final snapshot %+v %v", got, err)
	}
	if _, err := ds.svc.Authenticate(ctx, a.Session.Token); account.CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID &&
		account.CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED {
		t.Errorf("A's token after takeover: %v", err)
	}
	_, snap = ds.enter(t, winner, 701)
	if snap.GetSelf().GetPosition().GetXMm() != 4322 {
		t.Errorf("new device entered with %v, want the final save", snap.GetSelf().GetPosition())
	}
}
