package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/authredis"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

const smokeOrigin = "http://localhost:5173"

// smokePass is a throwaway test secret, built so no literal looks like one.
var smokePass = strings.Repeat("pw", 6)

type smokeClient struct {
	t     *testing.T
	base  string
	token string
}

func (c *smokeClient) call(method string, req, resp proto.Message) int {
	c.t.Helper()
	body, err := protojson.Marshal(req)
	if err != nil {
		c.t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodPost, c.base+"/shj.v1.AccountService/"+method, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusOK {
		if err := protojson.Unmarshal(b, resp); err != nil {
			c.t.Fatalf("%s: %v (%s)", method, err, b)
		}
	} else {
		c.t.Logf("%s: %d %s", method, res.StatusCode, b)
	}
	return res.StatusCode
}

// startSmoke assembles the real process on the dev stores (temporary schema
// and key prefix) and serves on ephemeral loopback ports.
func startSmoke(t *testing.T) (*persisttest.Fixture, addrs, map[string]string, func() error) {
	t.Helper()
	f := persisttest.New(t)
	env := devEnv(t)
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(context.Background(), s, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan addrs, 1)
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, p, stores{pool: f.Pool, rdb: f.Redis, prefix: f.Prefix}, discardLog(), func(a addrs) { ready <- a })
	}()
	var a addrs
	select {
	case a = <-ready:
	case err := <-done:
		t.Fatalf("serve: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("serve did not start")
	}
	stop := func() error { cancel(); return <-done }
	t.Cleanup(func() { cancel() })
	return f, a, env, stop
}

// agreementVersion reads the current registration agreement before
// registering, as the registration page does (P2-B18).
func agreementVersion(t *testing.T, c *smokeClient) uint32 {
	t.Helper()
	var a pb.GetRegistrationAgreementResponse
	if code := c.call("GetRegistrationAgreement", &pb.GetRegistrationAgreementRequest{}, &a); code != http.StatusOK ||
		a.GetAgreementVersion() == 0 || a.GetDocumentKey() == "" {
		t.Fatalf("agreement %d %v", code, &a)
	}
	return a.GetAgreementVersion()
}

// smokePortal checks the login page's pre-login reads against the formal
// configuration: one server (the current one) with no counts before login
// and the account's character count after; the configured announcement.
func smokePortal(t *testing.T, c *smokeClient, wantCount uint32) {
	t.Helper()
	var servers pb.ListServersResponse
	if code := c.call("ListServers", &pb.ListServersRequest{}, &servers); code != http.StatusOK || len(servers.GetServers()) != 1 {
		t.Fatalf("servers %d %v", code, &servers)
	}
	s := servers.GetServers()[0]
	if s.GetServerId() != "server_qingqiu" || s.GetStatus() != pb.ServerStatus_SERVER_STATUS_NEW || !s.GetRecommended() ||
		servers.GetCharacterCountsIncluded() != (c.token != "") || s.GetCharacterCount() != wantCount {
		t.Errorf("servers %v", &servers)
	}
	var notices pb.ListAnnouncementsResponse
	if code := c.call("ListAnnouncements", &pb.ListAnnouncementsRequest{}, &notices); code != http.StatusOK {
		t.Fatalf("announcements %d", code)
	}
	found := false
	for _, n := range notices.GetAnnouncements() {
		found = found || n.GetAnnouncementId() == "notice_p2_welcome"
	}
	if !found {
		t.Errorf("announcements %v", &notices)
	}
}

func smokeAccount(t *testing.T, c *smokeClient) (ticket string, characterID int64) {
	t.Helper()
	smokePortal(t, c, 0)
	if code := c.call("Register", &pb.RegisterRequest{RequestId: "r0", AccountName: "smoke01", Password: smokePass,
		DeviceId: "dev-smoke"}, &pb.RegisterResponse{}); code != http.StatusBadRequest {
		t.Fatalf("register without agreement %d, want 400", code)
	}
	if code := c.call("Register", &pb.RegisterRequest{RequestId: "r1", AccountName: "smoke01", Password: smokePass,
		DeviceId: "dev-smoke", AgreementVersion: agreementVersion(t, c)}, &pb.RegisterResponse{}); code != http.StatusOK {
		t.Fatalf("register %d", code)
	}
	var login pb.LoginResponse
	if code := c.call("Login", &pb.LoginRequest{AccountName: "smoke01", Password: smokePass, DeviceId: "dev-smoke"}, &login); code != http.StatusOK {
		t.Fatalf("login %d", code)
	}
	c.token = login.GetSessionToken()
	var created pb.CreateCharacterResponse
	if code := c.call("CreateCharacter", &pb.CreateCharacterRequest{RequestId: "c1", Name: "青云子", ClassId: "qmj",
		Appearance: &pb.CharacterAppearance{PresetId: "default"}}, &created); code != http.StatusOK {
		t.Fatalf("create %d", code)
	}
	smokePortal(t, c, 1)
	var sel pb.SelectCharacterResponse
	if code := c.call("SelectCharacter", &pb.SelectCharacterRequest{CharacterId: created.GetCharacter().GetCharacterId()}, &sel); code != http.StatusOK {
		t.Fatalf("select %d", code)
	}
	id, _ := json.Number(created.GetCharacter().GetCharacterId()).Int64()
	return sel.GetConnectionTicket(), id
}

type wsConn struct {
	t *testing.T
	c *websocket.Conn
}

func (w wsConn) send(env *pb.Envelope) {
	w.t.Helper()
	b, _ := proto.Marshal(env)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.c.Write(ctx, websocket.MessageBinary, b); err != nil {
		w.t.Fatal(err)
	}
}

// next reads envelopes until match accepts one.
func (w wsConn) next(match func(*pb.Envelope) bool) *pb.Envelope {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		_, b, err := w.c.Read(ctx)
		if err != nil {
			w.t.Fatalf("read: %v", err)
		}
		var env pb.Envelope
		if err := proto.Unmarshal(b, &env); err != nil {
			w.t.Fatal(err)
		}
		if n := env.GetDisconnectNotice(); n != nil {
			w.t.Fatalf("disconnected: %v", n)
		}
		if match(&env) {
			return &env
		}
	}
}

// Register → login → create → select → WebSocket handshake → enter → move
// on the assembled process; /healthz answers; on shutdown the character
// leaves, its final position is saved, its lease freed and the telemetry
// files hold the session events (P1-D11 smoke).
func TestP1D11SmokeOnDevStores(t *testing.T) {
	f, a, env, stop := startSmoke(t)
	base := "http://" + a.game.String()
	res, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(string(hb), `"config_hash"`) {
		t.Fatalf("healthz %d %s", res.StatusCode, hb)
	}
	ticket, charID := smokeAccount(t, &smokeClient{t: t, base: base})

	ctx := context.Background()
	c, _, err := websocket.Dial(ctx, "ws://"+a.game.String()+gatewayPath, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {smokeOrigin}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	w := wsConn{t: t, c: c}
	w.send(&pb.Envelope{ProtocolVersion: 2, Seq: 1, RequestId: "hs", Payload: &pb.Envelope_HandshakeRequest{
		HandshakeRequest: &pb.HandshakeRequest{ProtocolVersion: 2, ClientBuild: "smoke", ConnectionTicket: ticket}}})
	w.next(func(e *pb.Envelope) bool { return e.GetHandshakeResponse() != nil })
	w.send(&pb.Envelope{ProtocolVersion: 2, Seq: 2, RequestId: "enter", Payload: &pb.Envelope_EnterWorldRequest{
		EnterWorldRequest: &pb.EnterWorldRequest{}}})
	snap := w.next(func(e *pb.Envelope) bool { return e.GetWorldSnapshot() != nil || e.GetError() != nil })
	if snap.GetWorldSnapshot().GetMapId() != "w01" {
		t.Fatalf("enter: %v", snap)
	}
	start := snap.GetWorldSnapshot().GetSelf().GetPosition()
	for i := uint64(0); i < 10; i++ {
		w.send(&pb.Envelope{ProtocolVersion: 2, Seq: 3 + i, Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{
			Seq: uint32(1 + i), Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}}, ReportedPosition: start}}})
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)

	if err := stop(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	var x, y int64
	if err := f.Pool.QueryRow(ctx, "SELECT pos_x_mm, pos_y_mm FROM character_world_state WHERE character_id = $1", charID).Scan(&x, &y); err != nil {
		t.Fatalf("saved state: %v", err)
	}
	if x == int64(start.GetXMm()) && y == int64(start.GetYMm()) {
		t.Errorf("saved position %d,%d did not move from %v", x, y, start)
	}
	if _, held, err := authredis.New(f.Redis, f.Prefix, bind.AuthRate{}).CharacterLease(ctx, charID); err != nil || held {
		t.Errorf("lease after shutdown: held %v %v", held, err)
	}
	for _, name := range []string{"world.session.entered", "account.session.authenticated"} {
		matches, _ := filepath.Glob(filepath.Join(env["SHJ_TELEMETRY_DIR"], "*", name+".jsonl"))
		if len(matches) == 0 {
			t.Errorf("no telemetry file for %s", name)
			continue
		}
		if b, _ := os.ReadFile(matches[0]); len(b) == 0 {
			t.Errorf("empty telemetry file for %s", name)
		}
	}
}
