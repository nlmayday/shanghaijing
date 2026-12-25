package account_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/authredis"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

const pw = "Zq7-hunter-Pw"

// ACCOUNT-AUTH-RATE-V1 initial values (DEC-2026-106②); TestFormalParams
// checks that data/config still holds them.
var authRate = bind.AuthRate{
	AccountFailWindow: 900000, AccountFailCount: 5, AccountLockout: 900000,
	Device:           bind.RateDimension{Window: 60000, Count: 10, Burst: 10},
	IP:               bind.RateDimension{Window: 60000, Count: 30, Burst: 30},
	IPRegisterWindow: 3600000, IPRegisterCount: 10,
}

var sessionParams = account.SessionParams{SessionTTLMs: 604800000, TicketTTLMs: 60000, TakeoverTTLMs: 120000,
	ReverifyTTLMs: 120000}

// charRules is account/names, account/slots, class/classes and the first
// realm node as entered in data/config (TestFormalParams checks it).
var charRules = account.CharacterRules{
	Names: account.NameRules{MinChars: 2, MaxChars: 8, Normalization: "NFKC", AllowedScripts: []string{"HAN"},
		ForbiddenCls:  []string{"CONTROL", "WHITESPACE", "ZERO_WIDTH", "PUNCTUATION", "SYMBOL"},
		Impersonation: []string{"官方", "客服", "管理员", "系统", "GM", "运营", "管理"}},
	SlotCount:   4,
	Classes:     map[string]bool{"qmj": true, "zyw": false, "bcd": false, "wly": false},
	InitialNode: 1,
	SpawnMap:    "w01",
}

type stack struct {
	svc  *account.Service
	clk  *clock.Fake
	f    *persisttest.Fixture
	logs *syncBuffer
	db   *accountdb.Store
	// rs and events serve the P2-B16 deletion tests (leases, emitted events).
	rs     *authredis.Store
	events *eventLog
}

// eventLog records the account events (P2-B16: a restore emits no creation).
type eventLog struct {
	mu     sync.Mutex
	events []account.Event
}

func (l *eventLog) Emit(_ context.Context, e account.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, e)
}

func (l *eventLog) count(name string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, e := range l.events {
		if e.Name == name {
			n++
		}
	}
	return n
}

// deletionRules is account/deletion as entered in data/config
// (TestFormalDeletionRules checks it).
var deletionRules = account.DeletionRules{RecycleDays: 7, QuotaCount: 3, QuotaWindowDays: 30, NameRetentionDays: 30,
	PurgeSweepMs: 600000, PurgeBatch: 500}

// syncBuffer is a goroutine-safe log sink.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newStack(t *testing.T, rdb *redis.Client) *stack {
	t.Helper()
	f := persisttest.New(t)
	if rdb == nil {
		rdb = f.Redis
	}
	ctx := context.Background()
	logs := &syncBuffer{}
	logger := log.New(logs, slog.LevelDebug)
	rn, err := account.NewDevPassthrough(ctx, account.EnvTest, logger)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))
	ids, err := id.NewSnowflake(clk, 1, id.DefaultEpoch)
	if err != nil {
		t.Fatal(err)
	}
	rs := authredis.New(rdb, f.Prefix, authRate)
	events := &eventLog{}
	db := accountdb.New(f.Pool)
	svc, err := account.NewService(account.Config{
		Env:        account.EnvTest,
		Argon2:     account.Argon2Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltBytes: 16, KeyBytes: 32},
		Policy:     account.CredentialPolicy{NameMinChars: 4, NameMaxChars: 20, PasswordMinChars: 8, PasswordMaxChars: 64},
		RealName:   rn,
		Session:    sessionParams,
		Characters: charRules,
		// Runtime: one slot per CPU in production; the tests run many
		// logins in parallel, so allow plenty.
		HashConcurrency: 64,
		HashWait:        10 * time.Second,
		InitialAssets:   testInitialAssets,
		Deletion:        deletionRules,
		Agreement:       agreementRules,
	}, account.Deps{Accounts: db, Characters: db, Limiter: rs, Sessions: rs, Leases: rs,
		Connections: account.ConnectionEnderFunc(func(context.Context, int64, int64, pb.TakeoverReason) error { return nil }),
		IDs:         ids, Clock: clk, Log: logger, Events: events, Lifecycles: db, Reverify: rs})
	if err != nil {
		t.Fatal(err)
	}
	return &stack{svc: svc, clk: clk, f: f, logs: logs, db: db, rs: rs, events: events}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// flushPrefix deletes every key of the test prefix (except the fixture's
// own marker), as if Redis had lost its data.
func (s *stack) flushPrefix(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	it := s.f.Redis.Scan(ctx, 0, s.f.Prefix+"*", 200).Iterator()
	for key := range it.Vals(ctx) {
		if strings.HasSuffix(key, "__created") {
			continue
		}
		if err := s.f.Redis.Del(ctx, key).Err(); err != nil {
			t.Fatal(err)
		}
	}
	if err := it.Err(); err != nil {
		t.Fatal(err)
	}
}

func (s *stack) register(t *testing.T, name, dev, ip string) error {
	t.Helper()
	_, err := s.svc.Register(context.Background(), account.RegisterInput{AgreementVersion: agreementVersion, AccountName: name, Password: pw, DeviceID: dev, RemoteIP: ip})
	return err
}

func (s *stack) login(name, pass, dev, ip string) error {
	_, err := s.svc.Login(context.Background(), account.LoginInput{AccountName: name, Password: pass, DeviceID: dev, RemoteIP: ip})
	return err
}

func wantCode(t *testing.T, what string, err error, code pb.ErrorCode) {
	t.Helper()
	if account.CodeOf(err) != code && !(code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED && err == nil) {
		t.Errorf("%s: got %v, want %s", what, err, code)
	}
}

const ok = pb.ErrorCode_ERROR_CODE_UNSPECIFIED

// Five failures in 15 minutes lock the account for 15 minutes, even for the
// right password and from another device; the lock then expires.
func TestAccountLockout(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	if err := s.register(t, "alice", "reg", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		wantCode(t, fmt.Sprintf("failure %d", i+1), s.login("alice", "wrong-pass", fmt.Sprintf("d%d", i), "198.51.100.2"),
			pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS)
		s.clk.Advance(time.Minute)
	}
	wantCode(t, "right password while locked", s.login("alice", pw, "d9", "198.51.100.3"), pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_LOCKED)
	wantCode(t, "other device while locked", s.login("alice", pw, "fresh-device", "198.51.100.4"), pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_LOCKED)
	s.clk.Advance(15*time.Minute + time.Second)
	wantCode(t, "after lockout", s.login("alice", pw, "d9", "198.51.100.3"), ok)
	var status string
	if err := s.f.Pool.QueryRow(context.Background(), "SELECT status FROM accounts").Scan(&status); err != nil || status != "NORMAL" {
		t.Errorf("status %q (%v): limiting must not penalise", status, err)
	}
}

// Failures older than the 15-minute window do not count.
func TestFailureWindowSlides(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	if err := s.register(t, "alice", "reg", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		wantCode(t, "failure", s.login("alice", "wrong-pass", fmt.Sprintf("a%d", i), "198.51.100.2"), pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS)
	}
	s.clk.Advance(16 * time.Minute)
	wantCode(t, "fifth failure after window", s.login("alice", "wrong-pass", "b", "198.51.100.2"), pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS)
	wantCode(t, "not locked", s.login("alice", pw, "c", "198.51.100.2"), ok)
}

// One IP may make 30 login or register requests at once, then one per two
// seconds; other IPs are unaffected; registration is also capped at 10 per
// IP per hour.
func TestIPLimits(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	const ip = "198.51.100.10"
	for i := range 10 {
		wantCode(t, fmt.Sprintf("register %d", i), s.register(t, fmt.Sprintf("user%02d", i), fmt.Sprintf("r%d", i), ip), ok)
	}
	wantCode(t, "11th register", s.register(t, "user10", "r10", ip), pb.ErrorCode_ERROR_CODE_AUTH_REGISTER_IP_RATE_LIMITED)
	for i := range 19 { // 11 register attempts + 19 logins = 30
		wantCode(t, fmt.Sprintf("login %d", i), s.login("user00", pw, fmt.Sprintf("l%d", i), ip), ok)
	}
	wantCode(t, "31st request", s.login("user00", pw, "l99", ip), pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED)
	wantCode(t, "other ip", s.login("user00", pw, "m1", "198.51.100.11"), ok)
	s.clk.Advance(2 * time.Second)
	wantCode(t, "refilled one", s.login("user00", pw, "m2", ip), ok)
	wantCode(t, "then limited", s.login("user00", pw, "m3", ip), pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED)
	s.clk.Advance(time.Hour)
	wantCode(t, "register next hour", s.register(t, "user10", "r10", ip), ok)
}

// One device may make 10 authentication requests at once.
func TestDeviceLimit(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	if err := s.register(t, "alice", "reg", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		wantCode(t, fmt.Sprintf("login %d", i), s.login("alice", pw, "dev-x", fmt.Sprintf("198.51.100.%d", 20+i)), ok)
	}
	wantCode(t, "11th", s.login("alice", pw, "dev-x", "198.51.100.40"), pb.ErrorCode_ERROR_CODE_AUTH_DEVICE_RATE_LIMITED)
	wantCode(t, "other device", s.login("alice", pw, "dev-y", "198.51.100.40"), ok)
	s.clk.Advance(6 * time.Second)
	wantCode(t, "refilled", s.login("alice", pw, "dev-x", "198.51.100.41"), ok)
}

// Redis down: login and registration fail with UNAVAILABLE.
func TestRedisUnavailable(t *testing.T) {
	t.Parallel()
	dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = dead.Close() })
	s := newStack(t, dead)
	wantCode(t, "register", s.register(t, "alice", "d", "198.51.100.1"), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
	wantCode(t, "login", s.login("alice", pw, "d", "198.51.100.1"), pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
}
