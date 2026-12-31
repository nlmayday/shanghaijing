package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/worldload"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// env is what every bot of a process shares: the map it plans on and the
// configuration values it obeys (all read from data/config, nothing hard
// coded: reconnect back-off, login rate, anti-cheat parameters).
type env struct {
	nv        *navigator
	mapHash   string
	net       bind.WorldNet
	authRate  bind.AuthRate
	antiCheat bind.AntiCheat
	// basicInterval is each class's base attack interval
	// (classes.base_attack_interval_ms): the basic attack's cooldown.
	basicInterval map[string]time.Duration
	// loot is the hunt-and-loot script's camp configuration (nil when the
	// map has no warehouse and buyback NPC).
	loot *lootData
	// killsPerHour is the standard player's kill rate
	// (ECO-CYCLE-V1 kills_per_hour, ISS-399).
	killsPerHour int64
	// lootless are the monster templates the loot script skips.
	lootless map[string]bool
}

// safeZoneFn is the map's safe-zone test (nil when the env has no map).
func (e *env) safeZoneFn() func(geom.Pt) bool {
	if e == nil || e.nv == nil || e.nv.m == nil {
		return nil
	}
	return e.nv.m.InSafeZone
}

// loadEnv loads the configuration and bakes map mapID from the repository
// data directory (data/config, data/schema, data/maps).
func loadEnv(dataDir, mapID string) (*env, error) {
	snap, err := worldload.Config(filepath.Join(dataDir, "config"), filepath.Join(dataDir, "schema"))
	if err != nil {
		return nil, err
	}
	maps, err := worldload.Maps(filepath.Join(dataDir, "maps"), snap)
	if err != nil {
		return nil, err
	}
	e := &env{}
	for _, m := range maps {
		if m.ID == mapID {
			e.nv, e.mapHash = newNavigator(m.Map), m.ContentHash
		}
	}
	if e.nv == nil {
		return nil, fmt.Errorf("没有地图 %s", mapID)
	}
	if e.net, err = bind.BindWorldNet(snap); err != nil {
		return nil, err
	}
	if e.authRate, err = bind.BindAuthRate(snap); err != nil {
		return nil, err
	}
	if e.antiCheat, err = bind.BindAntiCheat(snap); err != nil {
		return nil, err
	}
	if p, err := snap.ResolveParam(killsPerHourRef); err == nil {
		e.killsPerHour = paramInt(p.Value)
	}
	e.lootless = lootlessTemplates(snap.TableRows)
	if d, err := bindLootData(snap.TableRows, e.nv.m); err == nil {
		e.loot = d
	}
	e.basicInterval = map[string]time.Duration{}
	for _, r := range snap.TableRows("class/classes") {
		id, _ := r.Data["class_id"].(string)
		if ms, ok := toInt(r.Data["base_attack_interval_ms"]); ok && id != "" {
			e.basicInterval[id] = time.Duration(ms) * time.Millisecond
		}
	}
	return e, nil
}

// toInt reads an integer configuration value whatever numeric type the
// loader decoded it to.
func toInt(v any) (int64, bool) {
	n, err := strconv.ParseInt(fmt.Sprint(v), 10, 64)
	return n, err == nil
}

// botSpec is one bot of a run.
type botSpec struct {
	index    int
	acct     poolAccount
	behavior string
	// direction moves by direction intents (joystick) instead of paths.
	direction bool
	seed      uint64
	// stallAfter is the loot script's stall window.
	stallAfter time.Duration
	// killsPerHour caps the loot script's kill rate (0: no cap).
	killsPerHour int64
}

// botResult is one bot's outcome.
type botResult struct {
	Account string  `json:"account"`
	Summary summary `json:"summary"`
	// Exit is empty when the bot ran to the end; otherwise why it stopped
	// early (an abnormal exit).
	Exit string `json:"exit,omitempty"`
	st   *stats
	acct poolAccount
}

// noReconnect are disconnect codes after which the client does not
// reconnect by itself (common.proto DisconnectNotice; P1-C 落地选择④).
func noReconnect(code pb.ErrorCode) bool {
	switch code {
	case pb.ErrorCode_ERROR_CODE_RATE_ABUSE_DISCONNECTED, pb.ErrorCode_ERROR_CODE_MAINTENANCE,
		pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD, pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION:
		return true
	}
	return false
}

// setup brings a bot from account to world: log in (the account already
// exists, made through the GM interface), pick or create its character,
// enter.
func setup(ctx context.Context, s *session, nameSeed uint64) error {
	if err := s.login(ctx); err != nil {
		return fmt.Errorf("登录：%w", err)
	}
	if err := s.ensureCharacter(ctx, nameSeed); err != nil {
		return fmt.Errorf("建角：%w", err)
	}
	s.acct.CharacterID = s.charID
	if err := s.connect(ctx, false); err != nil {
		return fmt.Errorf("进入世界：%w", err)
	}
	return nil
}

// runBot runs one bot until ctx ends. It reconnects after a lost
// connection with the configured back-off, resuming by connection ID.
func runBot(ctx context.Context, e *env, cfg sessionConfig, spec botSpec, log *slog.Logger) botResult {
	st := newStats()
	res := botResult{Account: spec.acct.Name, st: st}
	s := newSession(cfg, spec.acct, st)
	defer func() { res.acct = s.acct; res.Summary = st.summary() }()
	var a *actor
	if spec.behavior == behaviorLoot { // the actor sees the first snapshot
		a = newActor(e, e.loot, s, log)
	}
	if err := setup(ctx, s, spec.seed); err != nil {
		if ctx.Err() == nil {
			res.Exit = err.Error()
			st.count("error.setup")
		}
		return res
	}
	defer s.closeConn()
	b := newThinker(e, s, spec, a)
	log.Debug("bot in world", "account", spec.acct.Name, "class", s.st.classID, "behavior", spec.behavior,
		"map_hash_match", s.st.mapHash == e.mapHash)
	if s.worldSkew != 0 {
		log.Warn("world clock differs from the gateway clock", "account", spec.acct.Name, "skew", s.worldSkew)
	}
	if s.st.mapHash != e.mapHash {
		st.count("warn.map_hash_mismatch")
	}
	for ctx.Err() == nil {
		err := loop(ctx, s, b)
		if ctx.Err() != nil {
			break
		}
		if s.takenOver || noReconnect(s.disconnected) {
			res.Exit = fmt.Sprintf("断开（%s）：%v", codeName(s.disconnected), err)
			st.count("error.disconnected")
			return res
		}
		st.count("reconnect.attempt")
		if rerr := reconnect(ctx, e, s); rerr != nil {
			if ctx.Err() == nil {
				res.Exit = "重连失败：" + rerr.Error()
				st.count("error.reconnect_failed")
			}
			return res
		}
		st.count("reconnect.ok")
		log.Debug("reconnected", "account", spec.acct.Name)
		b.reconnected()
	}
	return res
}

// loop runs the think ticker over the current connection until it closes
// or ctx ends.
func loop(ctx context.Context, s *session, b thinker) error {
	t := time.NewTicker(thinkEvery)
	defer t.Stop()
	seen := len(s.corrections)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-s.c.in:
			s.handle(m)
		case <-s.c.closed:
			s.drain()
			return s.c.closeErr()
		case now := <-t.C:
			if len(s.corrections) != seen {
				seen = len(s.corrections)
				b.correct(s, now)
			}
			b.think(s, now)
		}
	}
}

// newThinker is the bot's script: the hunt-and-loot actor (a, made
// before entering the world) or the P1 brain.
func newThinker(e *env, s *session, spec botSpec, a *actor) runThinker {
	if a != nil {
		a.requestViews(time.Now(), true)
		b := newLootBot(a, spec.stallAfter)
		b.killsPerHour, b.startedAt = spec.killsPerHour, time.Now()
		return b
	}
	b := newBrain(spec.behavior, spec.direction, e.nv, spec.seed, spec.index)
	b.basicInterval = e.basicInterval[s.st.classID]
	return b
}

// runThinker is a thinker that can be told its connection was replaced.
type runThinker interface {
	thinker
	reconnected()
}

func (b *brain) reconnected() { b.mv.moving = false }

func (b *lootBot) reconnected() {
	b.a.br.mv.moving = false
	b.a.requestViews(time.Now(), true)
}

// reconnect follows net.reconnect_*: exponential back-off from the base
// delay to the cap with jitter, at most max tries; a dead session token is
// replaced by logging in again.
func reconnect(ctx context.Context, e *env, s *session) error {
	delay := time.Duration(e.net.ReconnectBaseDelay) * time.Millisecond
	maxDelay := time.Duration(e.net.ReconnectMaxDelay) * time.Millisecond
	var last error
	for try := int64(0); try < e.net.ReconnectMaxTries; try++ {
		jitter := time.Duration(rand.Int64N(int64(delay)*int64(e.net.ReconnectJitter)/10000 + 1))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay + jitter):
		}
		last = s.connect(ctx, true)
		if last == nil {
			return nil
		}
		switch errCode(last) {
		case pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED:
			if err := s.login(ctx); err != nil {
				last = err
			}
		}
		delay = min(delay*2, maxDelay)
	}
	return fmt.Errorf("%d 次：%w", e.net.ReconnectMaxTries, last)
}

// runOptions is one run of N bots.
type runOptions struct {
	bots     []botSpec
	cfg      sessionConfig
	duration time.Duration
	// startGap spaces bot starts so logins stay inside the per-IP login
	// rate (ACCOUNT-AUTH-RATE-V1 ip.*).
	startGap time.Duration
}

// loginGap is the start spacing that keeps n logins within the IP login
// bucket: the burst goes at once, the rest at the refill rate.
func loginGap(r bind.AuthRate, n int) time.Duration {
	ip := r.IP
	if ip.Count <= 0 || int64(n) <= ip.Burst/2 {
		return 0
	}
	// Use at most half the bucket so a player sharing the IP is not locked out.
	return time.Duration(int64(ip.Window)*2/ip.Count) * time.Millisecond
}

// run starts the bots, waits for the duration and collects the results.
func run(ctx context.Context, e *env, o runOptions, log *slog.Logger) []botResult {
	ctx, cancel := context.WithTimeout(ctx, o.duration)
	defer cancel()
	out := make([]botResult, len(o.bots))
	var wg sync.WaitGroup
	for i, spec := range o.bots {
		if i > 0 && o.startGap > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(o.startGap):
			}
		}
		if ctx.Err() != nil {
			out[i] = botResult{Account: spec.acct.Name, Exit: "未启动：时间到", st: newStats(), acct: spec.acct}
			continue
		}
		wg.Add(1)
		go func(i int, spec botSpec) {
			defer wg.Done()
			cfg := o.cfg
			cfg.seed = spec.seed
			out[i] = runBot(ctx, e, cfg, spec, log)
		}(i, spec)
	}
	wg.Wait()
	return out
}

var errNoAccounts = errors.New("账号池没有足够的账号")
