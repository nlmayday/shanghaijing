package main

// Integration tests against the deployed server on the dev machine
// (make test). The target is SHJ_BOT_BASE_URL or http://$SHJ_DEV_HOST:18020;
// without either the tests skip, and fail when SHJ_TEST_REQUIRE_STORES=1
// (make test requires the dev machine). Bot accounts come from the pool
// file SHJ_BOT_ACCOUNTS; missing ones are created through the GM interface
// (SHJ_GM_KEY, P2-B17: no player registration of bot_ names).

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

type itEnv struct {
	base string
	e    *env
	mu   sync.Mutex // guards pool and used: the suites run in parallel
	pool *pool
	used map[string]bool
}

var (
	itOnce   sync.Once
	itShared *itEnv
	itErr    error
)

// integration runs only on the make test path (SHJ_TEST_REQUIRE_STORES=1,
// target from SHJ_DEV_HOST) or with an explicit SHJ_BOT_BASE_URL; make
// check exports SHJ_DEV_HOST too, so the host alone does not enable it.
func integration(t *testing.T) *itEnv {
	t.Helper()
	base := os.Getenv("SHJ_BOT_BASE_URL")
	required := os.Getenv("SHJ_TEST_REQUIRE_STORES") == "1"
	if base == "" && required && os.Getenv("SHJ_DEV_HOST") != "" {
		base = "http://" + os.Getenv("SHJ_DEV_HOST") + ":18020"
	}
	if base == "" {
		if required {
			t.Fatal("make test 要连开发机：没有 SHJ_DEV_HOST / SHJ_BOT_BASE_URL")
		}
		t.Skip("集成测试只在 make test（SHJ_TEST_REQUIRE_STORES=1）或给了 SHJ_BOT_BASE_URL 时运行")
	}
	if testing.Short() {
		t.Skip("-short")
	}
	itOnce.Do(func() {
		e, err := loadEnv(filepath.Join("..", "..", "..", "data"), "w01")
		if err != nil {
			itErr = err
			return
		}
		file := os.Getenv("SHJ_BOT_ACCOUNTS")
		if file == "" {
			file = filepath.Join(os.TempDir(), "shj-bot-test-accounts.json")
		}
		p, err := loadPool(file)
		if err != nil {
			itErr = err
			return
		}
		itShared = &itEnv{base: base, e: e, pool: p, used: map[string]bool{}}
	})
	if itErr != nil {
		t.Fatal(itErr)
	}
	return itShared
}

// reserve takes a ready pool account no other test of this run uses.
func (it *itEnv) reserve() (poolAccount, bool) {
	it.mu.Lock()
	defer it.mu.Unlock()
	got := it.pool.take(1, it.used)
	if len(got) == 0 {
		return poolAccount{}, false
	}
	it.used[got[0].Name] = true
	return got[0], true
}

// fresh creates a new account through the GM interface (P2-B17: player
// registration refuses bot_ names). The password is kept in the pool before
// the call. Without SHJ_GM_KEY the test fails with a clear message instead of
// falling back to registration.
func (it *itEnv) fresh(t *testing.T) poolAccount {
	t.Helper()
	g, err := newGMClient(gmURLDefault(os.Getenv), os.Getenv("SHJ_GM_KEY"))
	if err != nil {
		t.Fatalf("连开发机的套件要先用 GM 建号，不再走玩家注册（P2-B17）：%v", err)
	}
	it.mu.Lock()
	a := poolAccount{Name: accountName(labelOr(""), len(it.pool.Accounts)), Password: newPassword()}
	it.pool.add(a)
	it.used[a.Name] = true
	err = it.pool.save()
	it.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gmTimeout)
	defer cancel()
	if _, err := g.provision(ctx, []*pb.BotAccountSpec{{AccountName: a.Name, Password: a.Password}}); err != nil {
		t.Fatalf("GM 建号 %s：%v", a.Name, err)
	}
	return a
}

func (it *itEnv) keep(a poolAccount) {
	it.mu.Lock()
	defer it.mu.Unlock()
	it.pool.add(a)
	_ = it.pool.save()
}

// account brings a pool account into the world, creating a new one through
// the GM interface when the pool is short.
func (it *itEnv) account(t *testing.T, ctx context.Context) *session {
	t.Helper()
	cfg := sessionConfig{base: it.base, build: "shj-bot-test", seed: uint64(time.Now().UnixNano())}
	a, ok := it.reserve()
	if !ok {
		a = it.fresh(t)
	}
	s := newSession(cfg, a, newStats())
	t.Cleanup(s.closeConn)
	if err := setup(ctx, s, false, cfg.seed); err != nil {
		t.Fatalf("account %s: %v", a.Name, err)
	}
	it.keep(s.acct)
	return s
}

// One bot (account made through GM) does the whole script: log in, create a character,
// enter the world, walk a route, attack the nearest monster, die, respawn,
// drop the connection and resume (P1-D09 测试先行 1; P1-B11 resume).
func TestBotFullScript(t *testing.T) {
	t.Parallel()
	it := integration(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	s := newSession(sessionConfig{base: it.base, build: "shj-bot-test", seed: 11}, it.fresh(t), newStats())
	t.Cleanup(s.closeConn)
	r, err := fullScript(ctx, it.e, s)
	if s.charID != "" {
		it.keep(s.acct)
	}
	if err != nil {
		t.Fatalf("script: %v (so far %+v) counters %v", err, r, s.stats.summary().Counters)
	}
	t.Logf("script: %+v counters %v", r, s.stats.summary().Counters)
	if !r.Entered || !r.Walked {
		t.Errorf("entered %v walked %v", r.Entered, r.Walked)
	}
	if r.DamageDealt == 0 {
		t.Error("no damage dealt to a monster")
	}
	if !r.Died || !r.Respawned {
		t.Errorf("died %v respawned %v", r.Died, r.Respawned)
	}
	if !r.Resumed || !r.ResumeSeqKnown {
		t.Errorf("resumed %v seq known %v", r.Resumed, r.ResumeSeqKnown)
	}
	if r.PositionKeptMm > 1000 {
		t.Errorf("position moved %d mm across the reconnect", r.PositionKeptMm)
	}
	if r.NonLagRejections != 0 {
		t.Errorf("%d non-LAG movement rejections during normal play", r.NonLagRejections)
	}
}

// Illegal movement: over speed, a burst big displacement, a coordinate
// jump, through a wall, across a corner, and an extra slack on every
// segment are each refused and pulled back (SEC-001, SEC-002, SEC-007).
func TestIllegalMovementSuite(t *testing.T) {
	t.Parallel()
	it := integration(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	s := it.account(t, ctx)
	results, err := illegalMoveSuite(ctx, it.e, s)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"SEC-001 over speed", "SEC-001 burst displacement", "SEC-001 coordinate jump",
		"SEC-002 through wall", "SEC-002 across corner", "SEC-007 slack per segment"}
	var names []string
	for _, r := range results {
		names = append(names, r.Name)
		t.Logf("%s: got %v, correction %d mm from the illegal position", r.Name, r.Got, r.PulledBackMm)
		hit := false
		for _, g := range r.Got {
			hit = hit || slices.Contains(r.Want, g)
		}
		if !hit {
			t.Errorf("%s: corrections %v, want one of %v", r.Name, r.Got, r.Want)
		}
		// The correction goes back to the last accepted position: at least
		// one illegal step (≥ 500 mm in every case) away from the claim.
		if r.PulledBackMm < 500 {
			t.Errorf("%s: correction only %d mm from the illegal position: not pulled back", r.Name, r.PulledBackMm)
		}
	}
	if !slices.Equal(names, want) {
		t.Errorf("cases = %v, want %v", names, want)
	}
}

// Weak network: 300 ms one-way delay and 8 % loss on the uplink, normal
// movement for two minutes: no rejection other than LAG (SEC-004).
func TestWeakNetworkSuiteSEC004(t *testing.T) {
	t.Parallel()
	it := integration(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	s := it.account(t, ctx)
	rej, err := weakNetSuite(ctx, it.e, s, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("counters %v", s.stats.summary().Counters)
	if rej == nil {
		t.Fatal("weak network suite returned no tally")
	}
	for reason, n := range rej {
		if reason != "LAG" && n > 0 {
			t.Errorf("%d %s rejections under 300 ms / 8%% loss", n, reason)
		}
	}
	if s.stats.summary().Counters["move.intents"] < 20 {
		t.Errorf("only %d move intents sent; the bot did not really move", s.stats.summary().Counters["move.intents"])
	}
}

// Over-rate: move intents and skill submits sent beyond their buckets are
// dropped or refused and the connection is finally closed (SEC-005, the
// two classes of P1).
func TestOverrateSuiteSEC005(t *testing.T) {
	t.Parallel()
	it := integration(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	s := it.account(t, ctx)
	for _, class := range []string{classMove, classSkill} {
		r, err := overrateSuite(ctx, s, class)
		if err != nil {
			t.Fatalf("%s: %v", class, err)
		}
		t.Logf("%s flood: %+v", class, r)
		if r.Disconnect != pb.ErrorCode_ERROR_CODE_RATE_ABUSE_DISCONNECTED {
			t.Errorf("%s flood: disconnect %v, want RATE_ABUSE_DISCONNECTED", class, r.Disconnect)
		}
		if class == classSkill && r.RateLimited == 0 {
			t.Errorf("skill flood: no RATE_LIMITED refusal before the disconnect")
		}
		if r.Sent == 0 {
			t.Errorf("%s flood sent nothing", class)
		}
	}
}
