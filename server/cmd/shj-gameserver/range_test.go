//go:build shjrange

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// rangeEnv is the local range's environment in tests: ephemeral loopback
// ports and a temporary telemetry directory; nothing else is needed.
func rangeEnv(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"SHJ_GAME_ADDR":     "127.0.0.1:0",
		"SHJ_GM_ADDR":       "127.0.0.1:0",
		"SHJ_TELEMETRY_DIR": t.TempDir(),
		"SHJ_CONFIG_DIR":    filepath.Join(dataDir, "config"),
		"SHJ_SCHEMA_DIR":    filepath.Join(dataDir, "schema"),
		"SHJ_MAPS_DIR":      filepath.Join(dataDir, "maps"),
	}
}

// startRangeT starts the range process and returns its addresses and a
// stop function returning the process's exit error.
func startRangeT(t *testing.T, env map[string]string) (addrs, func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan addrs, 1)
	done := make(chan error, 1)
	go func() { done <- startRange(ctx, getenvOf(env), io.Discard, func(a addrs) { ready <- a }) }()
	select {
	case a := <-ready:
		stopped := false
		stop := func() error {
			if stopped {
				return nil
			}
			stopped = true
			cancel()
			return <-done
		}
		t.Cleanup(func() { _ = stop() })
		return a, stop
	case err := <-done:
		cancel()
		t.Fatalf("range did not start: %v", err)
	case <-time.After(60 * time.Second):
		cancel()
		t.Fatal("range did not start within 60 s")
	}
	return addrs{}, nil
}

// The range build serves only the range: the commands that open
// PostgreSQL and Redis are refused.
func TestRangeBuildRefusesStoreCommands(t *testing.T) {
	for _, cmd := range []string{"serve", "migrate"} {
		err := run(context.Background(), []string{cmd}, getenvOf(devEnv(t)), io.Discard)
		if err == nil || !strings.Contains(err.Error(), rangeBuildTag) {
			t.Errorf("%s in the range build: %v", cmd, err)
		}
	}
}

// The range listens on this machine only and never runs as a formal
// environment.
func TestRangeRefusesPublicAddressAndFormalEnv(t *testing.T) {
	for k, v := range map[string]string{"SHJ_GAME_ADDR": "0.0.0.0:0", "SHJ_GM_ADDR": "203.0.113.5:0", "SHJ_ENV": "production"} {
		env := rangeEnv(t)
		env[k] = v
		err := startRange(context.Background(), getenvOf(env), io.Discard, nil)
		if err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("%s=%s: %v", k, v, err)
		}
	}
}

// trap is a TCP listener that counts connections: the store URLs point at
// it, and the range must never dial it.
func trap(t *testing.T) (string, *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var n atomic.Int64
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			n.Add(1)
			_ = c.Close()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().String(), &n
}

type rangeEntryT struct {
	Ticket      string `json:"ticket"`
	GatewayPath string `json:"gateway_path"`
	CharacterID string `json:"character_id"`
}

// enterRange takes the no-login entry and enters the world over WebSocket;
// it returns the connection and the range snapshot (MAP_CHANGE).
func enterRange(t *testing.T, game string) (wsConn, *pb.WorldSnapshot) {
	t.Helper()
	res, err := http.Post("http://"+game+rangeEnterPath, "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var e rangeEntryT
	if res.StatusCode != http.StatusOK || json.Unmarshal(b, &e) != nil || e.Ticket == "" {
		t.Fatalf("enter %d %s", res.StatusCode, b)
	}
	return enterWithTicket(t, game, e.GatewayPath, e.Ticket)
}

// enterWithTicket hands the ticket over at the gateway and enters the
// world; it returns the connection and the range snapshot (MAP_CHANGE).
func enterWithTicket(t *testing.T, game, path, ticket string) (wsConn, *pb.WorldSnapshot) {
	t.Helper()
	c, _, err := websocket.Dial(context.Background(), "ws://"+game+path,
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {smokeOrigin}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	w := wsConn{t: t, c: c}
	w.send(&pb.Envelope{ProtocolVersion: 2, Seq: 1, RequestId: "hs", Payload: &pb.Envelope_HandshakeRequest{
		HandshakeRequest: &pb.HandshakeRequest{ProtocolVersion: 2, ClientBuild: "range-test", ConnectionTicket: ticket}}})
	w.next(func(e *pb.Envelope) bool { return e.GetHandshakeResponse() != nil })
	w.send(&pb.Envelope{ProtocolVersion: 2, Seq: 2, RequestId: "enter", Payload: &pb.Envelope_EnterWorldRequest{
		EnterWorldRequest: &pb.EnterWorldRequest{}}})
	env := w.next(func(e *pb.Envelope) bool {
		return e.GetError() != nil || e.GetWorldSnapshot().GetReason() == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE
	})
	if env.GetWorldSnapshot() == nil {
		t.Fatalf("enter: %v", env)
	}
	return w, env.GetWorldSnapshot()
}

func dummyIn(t *testing.T, snap *pb.WorldSnapshot) uint64 {
	t.Helper()
	for _, e := range snap.GetVisible() {
		if e.GetRef().GetKind() == pb.EntityKind_ENTITY_KIND_DUMMY {
			return e.GetRef().GetEntityId()
		}
	}
	t.Fatalf("no dummy in the range snapshot (%d visible)", len(snap.GetVisible()))
	return 0
}

// castOnDummy casts the class's basic attack on the dummy until a damage
// result for it arrives (P1-D15 done criterion, headless). A cast refused
// while the character is still action-locked (after the map change or the
// last cast's recovery) is sent again.
func castOnDummy(t *testing.T, w wsConn, dummy uint64, skill string) *pb.DamageDealt {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for seq := uint32(1); time.Now().Before(deadline); seq++ {
		w.send(&pb.Envelope{ProtocolVersion: 2, Seq: uint64(10 + seq), Payload: &pb.Envelope_SkillSubmit{
			SkillSubmit: &pb.SkillSubmit{CastSeq: seq, SkillId: skill, TargetEntityId: dummy}}})
		if hit := awaitDamage(t, w, dummy); hit != nil {
			if hit.GetHpDamage() <= 0 {
				t.Fatalf("damage on the dummy without HP damage: %v", hit)
			}
			return hit
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("no damage on the dummy within 10 s")
	return nil
}

// awaitDamage reads up to a second of envelopes for a damage result on
// dummy; nil after an action-locked refusal or when none came.
func awaitDamage(t *testing.T, w wsConn, dummy uint64) *pb.DamageDealt {
	t.Helper()
	var hit *pb.DamageDealt
	locked := false
	until := time.Now().Add(time.Second)
	for hit == nil && !locked && time.Now().Before(until) {
		w.next(func(e *pb.Envelope) bool {
			if err := e.GetError(); err != nil {
				if err.GetCode() != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED {
					t.Fatalf("cast refused: %v", err)
				}
				locked = true
			}
			for _, ev := range e.GetWorldTickUpdate().GetEvents() {
				if d := ev.GetDamageDealt(); d != nil && d.GetTargetEntityId() == dummy {
					hit = d
				}
			}
			return locked || hit != nil || e.GetWorldTickUpdate() != nil
		})
	}
	return hit
}

// One command, no login, no dev host: the range process enters the auto
// created test character into its private range next to a dummy, a cast
// hits the dummy, and with the store URLs set nothing ever dials them;
// everything the range emits is test-marked (P1-D15, TR-01, TR-32).
func TestRangeEnterCastNoStoreConnections(t *testing.T) {
	env := rangeEnv(t)
	addr, dialed := trap(t)
	env["SHJ_DATABASE_URL"] = "postgres://shj:x@" + addr + "/shj?sslmode=disable"
	env["SHJ_REDIS_URL"] = "redis://" + addr + "/0"
	a, stop := startRangeT(t, env)
	w, snap := enterRange(t, a.game.String())
	if !strings.Contains(snap.GetMapInstanceId(), "#r") || snap.GetMapId() != "test_range" {
		t.Errorf("entered %q, not a range instance", snap.GetMapInstanceId())
	}
	castOnDummy(t, w, dummyIn(t, snap), rangeDefaultSkill(t))
	if err := stop(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if n := dialed.Load(); n != 0 {
		t.Errorf("the range dialed the store URLs %d times", n)
	}
	assertTestMarked(t, env["SHJ_TELEMETRY_DIR"], "combat.damage.applied")
}

// rangeDefaultSkill is the basic attack of the range character's class.
func rangeDefaultSkill(t *testing.T) string {
	t.Helper()
	return defaultRangeClass + "_a0"
}

func assertTestMarked(t *testing.T, dir, event string) {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(dir, "*", event+".jsonl"))
	if len(matches) == 0 {
		t.Fatalf("no %s telemetry", event)
	}
	f, err := os.Open(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	n := 0
	for sc.Scan() {
		var e struct {
			TestMarked bool `json:"test_marked"`
		}
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil || !e.TestMarked {
			t.Errorf("%s not test-marked: %s", event, sc.Bytes())
		}
		n++
	}
	if n == 0 {
		t.Errorf("empty %s telemetry", event)
	}
}

type reloadReplyT struct {
	OK         bool     `json:"ok"`
	ConfigHash string   `json:"config_hash"`
	Errors     []string `json:"errors"`
}

func reload(t *testing.T, game string) (int, reloadReplyT) {
	t.Helper()
	res, err := http.Post("http://"+game+rangeReloadPath, "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var r reloadReplyT
	b, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("reload reply %d %s", res.StatusCode, b)
	}
	return res.StatusCode, r
}

func healthHash(t *testing.T, game string) string {
	t.Helper()
	res, err := http.Get("http://" + game + healthPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var h struct {
		ConfigHash string `json:"config_hash"`
	}
	if err := json.NewDecoder(res.Body).Decode(&h); err != nil {
		t.Fatal(err)
	}
	return h.ConfigHash
}

// copyDir copies the configuration tree so the test can edit it.
func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Reload validates the whole configuration first and swaps only a valid
// one; an invalid one keeps the old configuration and lists the errors
// (TR-23). After a swap the character enters its range again.
func TestRangeReloadConfig(t *testing.T) {
	env := rangeEnv(t)
	cfg := filepath.Join(t.TempDir(), "config")
	copyDir(t, env["SHJ_CONFIG_DIR"], cfg)
	env["SHJ_CONFIG_DIR"] = cfg
	a, _ := startRangeT(t, env)
	game := a.game.String()
	before := healthHash(t, game)

	file := filepath.Join(cfg, "skill", "skills.yaml")
	orig, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	bad := bytes.Replace(orig, []byte("range_m: 2.2"), []byte("range_m: not-a-number"), 1)
	if err := os.WriteFile(file, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	code, r := reload(t, game)
	if code != http.StatusUnprocessableEntity || r.OK || len(r.Errors) == 0 || r.ConfigHash != before {
		t.Errorf("invalid reload: %d %+v", code, r)
	}
	if h := healthHash(t, game); h != before {
		t.Errorf("config hash after a refused reload %s, want %s", h, before)
	}

	good := bytes.Replace(orig, []byte("range_m: 2.2"), []byte("range_m: 2.3"), 1)
	if err := os.WriteFile(file, good, 0o644); err != nil {
		t.Fatal(err)
	}
	code, r = reload(t, game)
	if code != http.StatusOK || !r.OK || r.ConfigHash == before {
		t.Fatalf("valid reload: %d %+v", code, r)
	}
	if h := healthHash(t, game); h != r.ConfigHash {
		t.Errorf("config hash after the swap %s, want %s", h, r.ConfigHash)
	}
	_, snap := enterRange(t, game)
	if dummyIn(t, snap) == 0 {
		t.Error("no dummy after the swap")
	}
}

// The browser path: the web client's own register, login, create and
// select on the range (all in memory) also lands the new character in its
// own range next to a dummy, and a cast hits it.
func TestRangeBrowserPathEntersRange(t *testing.T) {
	a, _ := startRangeT(t, rangeEnv(t))
	game := a.game.String()
	ticket, _ := smokeAccount(t, &smokeClient{t: t, base: "http://" + game})
	w, snap := enterWithTicket(t, game, gatewayPath, ticket)
	if snap.GetMapId() != "test_range" {
		t.Fatalf("entered %s", snap.GetMapId())
	}
	castOnDummy(t, w, dummyIn(t, snap), rangeDefaultSkill(t))
}

// The range's /healthz is readable from the local web dev server (CORS for
// an allowed origin), so the client's start-up check works across ports;
// an unknown origin gets no CORS header.
func TestRangeHealthAllowsDevOrigin(t *testing.T) {
	a, _ := startRangeT(t, rangeEnv(t))
	get := func(origin string) *http.Response {
		q, err := http.NewRequest(http.MethodGet, "http://"+a.game.String()+healthPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		q.Header.Set("Origin", origin)
		res, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res
	}
	res := get(smokeOrigin)
	if res.StatusCode != http.StatusOK || res.Header.Get("Access-Control-Allow-Origin") != smokeOrigin {
		t.Fatalf("healthz from %s: status %d, allow-origin %q", smokeOrigin, res.StatusCode, res.Header.Get("Access-Control-Allow-Origin"))
	}
	if got := get("http://evil.example").Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("healthz from unknown origin: allow-origin %q, want none", got)
	}
}

// The local web dev server's login page calls the account service across
// ports: the preflight (OPTIONS with Content-Type and Authorization) and the
// POST itself carry CORS for an allowed origin, and nothing for others.
func TestRangeAccountServiceAllowsDevOrigin(t *testing.T) {
	a, _ := startRangeT(t, rangeEnv(t))
	url := "http://" + a.game.String() + "/shj.v1.AccountService/ListServers"
	do := func(method, origin string) *http.Response {
		var body io.Reader
		if method == http.MethodPost {
			body = strings.NewReader("{}")
		}
		q, err := http.NewRequest(method, url, body)
		if err != nil {
			t.Fatal(err)
		}
		q.Header.Set("Origin", origin)
		if method == http.MethodOptions {
			q.Header.Set("Access-Control-Request-Method", http.MethodPost)
			q.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		} else {
			q.Header.Set("Content-Type", "application/json")
		}
		res, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res
	}
	pre := do(http.MethodOptions, smokeOrigin)
	if pre.StatusCode != http.StatusNoContent || pre.Header.Get("Access-Control-Allow-Origin") != smokeOrigin ||
		!strings.Contains(strings.ToLower(pre.Header.Get("Access-Control-Allow-Headers")), "content-type") ||
		!strings.Contains(strings.ToLower(pre.Header.Get("Access-Control-Allow-Headers")), "authorization") {
		t.Fatalf("preflight: status %d, allow-origin %q, allow-headers %q", pre.StatusCode,
			pre.Header.Get("Access-Control-Allow-Origin"), pre.Header.Get("Access-Control-Allow-Headers"))
	}
	if got := do(http.MethodPost, smokeOrigin); got.StatusCode != http.StatusOK || got.Header.Get("Access-Control-Allow-Origin") != smokeOrigin {
		t.Fatalf("POST: status %d, allow-origin %q", got.StatusCode, got.Header.Get("Access-Control-Allow-Origin"))
	}
	if got := do(http.MethodOptions, "http://evil.example").Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("preflight from unknown origin: allow-origin %q, want none", got)
	}
}
