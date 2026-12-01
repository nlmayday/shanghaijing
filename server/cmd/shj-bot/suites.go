package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// The suites drive one session through scripted scenarios against the
// real server and report what the server answered; the integration tests
// assert on the reports (P1-D09 测试先行).

// pump handles frames for d; a closed connection ends it early.
func (s *session) pump(ctx context.Context, d time.Duration) error {
	err := s.until(ctx, d, func() bool { return false })
	if err != nil && strings.HasPrefix(err.Error(), "timeout") {
		return nil
	}
	return err
}

// drive runs the brain until done() holds or the timeout passes.
func drive(ctx context.Context, s *session, b *brain, timeout time.Duration, done func() bool) error {
	t := time.NewTicker(thinkEvery)
	defer t.Stop()
	end := time.Now().Add(timeout)
	seen := len(s.corrections)
	for !done() {
		if time.Now().After(end) {
			return fmt.Errorf("timeout after %v", timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-s.c.in:
			s.handle(m)
		case <-s.c.closed:
			s.drain()
			return fmt.Errorf("%w: %v (notice %s)", errConnClosed, s.c.closeErr(), s.disconnected)
		case now := <-t.C:
			if len(s.corrections) != seen {
				seen = len(s.corrections)
				b.correct(s, now)
			}
			b.think(s, now)
		}
	}
	return nil
}

func rejections(s *session) int64 {
	var n int64
	for k, v := range s.stats.summary().Counters {
		if strings.HasPrefix(k, "reject.") {
			n += v
		}
	}
	return n
}

// scriptResult is the full script's checklist (D09 测试先行 1).
type scriptResult struct {
	Registered       bool // a new account was registered
	RegisterLimited  bool // registration hit the per-IP hourly limit (the script then used fallback)
	Entered          bool
	Walked           bool // reached a spawn circle along a route
	DamageDealt      int64
	Died, Respawned  bool
	Resumed          bool // reconnected with resume_connection_id
	ResumeSeqKnown   bool
	PositionKeptMm   int64 // distance between position before the drop and after resume
	NonLagRejections int64
}

// fullScript: register, log in, create a character, enter, walk to a
// spawn circle, attack the nearest monster, die, respawn, drop the
// connection and resume. When registration is rate limited the script
// continues with fallback (a pool account), if given.
func fullScript(ctx context.Context, e *env, s *session, register bool, fallback func() (poolAccount, bool)) (scriptResult, error) {
	var r scriptResult
	if register {
		if err := scriptRegister(ctx, s, &r, fallback); err != nil {
			return r, err
		}
	}
	if err := setup(ctx, s, false, s.cfg.seed); err != nil {
		return r, err
	}
	r.Entered = true
	if err := scriptPlay(ctx, e, s, &r); err != nil {
		return r, err
	}
	before := s.st.pos
	s.c.fail(errors.New("simulated network drop"))
	if err := s.connect(ctx, true); err != nil {
		return r, fmt.Errorf("重连：%w", err)
	}
	r.Resumed = true
	r.ResumeSeqKnown = s.c.hs.GetResumeSeqKnown()
	r.PositionKeptMm = dist(before, s.st.pos)
	r.NonLagRejections = rejections(s)
	return r, nil
}

// scriptRegister registers the session's account; on the per-IP hourly
// limit it switches to a fallback account.
func scriptRegister(ctx context.Context, s *session, r *scriptResult, fallback func() (poolAccount, bool)) error {
	err := s.register(ctx)
	switch code := errCode(err); {
	case err == nil:
		r.Registered = true
	case code == pb.ErrorCode_ERROR_CODE_AUTH_REGISTER_IP_RATE_LIMITED || code == pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED:
		r.RegisterLimited = true
		a, ok := fallback()
		if !ok {
			return fmt.Errorf("注册限流且没有备用账号：%w", err)
		}
		*s = *newSession(s.cfg, a, s.stats)
	default:
		return fmt.Errorf("注册：%w", err)
	}
	return nil
}

// scriptPlay walks to a spawn circle, hunts until three hits landed, keeps
// fighting until killed, respawns and stands still.
func scriptPlay(ctx context.Context, e *env, s *session, r *scriptResult) error {
	b := newBrain("route", false, e.nv, s.cfg.seed, 0)
	goal := e.nv.m.SpawnCircles()[0]
	b.route, b.next = []geom.Pt{goal.Center}, 0
	if err := drive(ctx, s, b, 3*time.Minute, func() bool {
		return geom.Dist2(s.st.pos, goal.Center) <= goal.RadiusMM*goal.RadiusMM
	}); err != nil {
		return fmt.Errorf("走到刷怪带：%w", err)
	}
	r.Walked = true
	b.behavior, b.basicInterval = "hunt", e.basicInterval[s.st.classID]
	if err := drive(ctx, s, b, 3*time.Minute, func() bool { return s.stats.counters["damage.dealt"] >= 3 }); err != nil {
		return fmt.Errorf("打怪：%w", err)
	}
	r.DamageDealt = s.stats.counters["damage.dealt"]
	if err := drive(ctx, s, b, 5*time.Minute, func() bool { return !s.st.alive() }); err != nil {
		return fmt.Errorf("等死亡：%w", err)
	}
	r.Died = true
	respawns := s.respawns
	if err := drive(ctx, s, b, time.Minute, func() bool { return s.respawns > respawns && s.st.alive() }); err != nil {
		return fmt.Errorf("复活：%w", err)
	}
	r.Respawned = true
	b.mv.halt(s)
	return s.pump(ctx, 1500*time.Millisecond)
}

// caseResult is one illegal movement case.
type caseResult struct {
	Name string
	Want []pb.CorrectionReason
	Got  []pb.CorrectionReason
	// PulledBackMm is how far the rejecting correction put the bot from
	// the illegal position it claimed or aimed at: the illegal move was
	// not adopted.
	PulledBackMm int64
}

const (
	reasonBudget  = pb.CorrectionReason_CORRECTION_REASON_BUDGET
	reasonJump    = pb.CorrectionReason_CORRECTION_REASON_JUMP
	reasonBlocked = pb.CorrectionReason_CORRECTION_REASON_BLOCKED
)

// cheat runs one case: step sends illegal input number i and returns the
// illegal position it claimed or aimed at; the case ends at the first
// rejection.
func (s *session) cheat(ctx context.Context, name string, want []pb.CorrectionReason, every time.Duration, steps int,
	step func(i int, truth geom.Pt) geom.Pt) (caseResult, error) {
	res := caseResult{Name: name, Want: want}
	truth := s.st.pos
	from := len(s.corrections)
	rejected := func() bool {
		for _, c := range s.corrections[from:] {
			if isRejection(c.GetReason()) {
				return true
			}
		}
		return false
	}
	var illegal geom.Pt
	for i := 0; i < steps && !rejected(); i++ {
		illegal = step(i, truth)
		if err := s.until(ctx, every, rejected); err != nil && !strings.HasPrefix(err.Error(), "timeout") {
			return res, err
		}
	}
	if err := s.until(ctx, 3*time.Second, rejected); err != nil && !strings.HasPrefix(err.Error(), "timeout") {
		return res, err
	}
	for _, c := range s.corrections[from:] {
		res.Got = append(res.Got, c.GetReason())
		if isRejection(c.GetReason()) {
			res.PulledBackMm = dist(illegal, toPt(c.GetPosition()))
		}
	}
	return res, s.resync(ctx)
}

// resync reports the authoritative position a few times so the budget
// bucket refills and the last accepted report is fresh (no LAG next case).
func (s *session) resync(ctx context.Context) error {
	for i := 0; i < 8; i++ {
		s.sendStop(s.st.pos, 0)
		if err := s.pump(ctx, 200*time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

// cornerCut finds, near a blocker vertex, a short segment between two
// standable points that the edge table blocks: cutting the corner.
func cornerCut(m terrainMap, corner geom.Pt) (geom.Pt, geom.Pt, bool) {
	for r := int64(1000); r <= 4000; r += 500 {
		for _, d := range [][4]int64{{1, -2, -1, 3}, {1, -1, -1, 1}, {2, -1, -1, 2}, {1, 1, -1, -1}} {
			a := geom.Pt{X: corner.X + d[0]*r, Y: corner.Y + d[1]*r}
			b := geom.Pt{X: corner.X + d[2]*r, Y: corner.Y + d[3]*r}
			if m.Standable(a) && m.Standable(b) && m.SegmentBlocked(a, b) {
				return a, b, true
			}
		}
	}
	return geom.Pt{}, geom.Pt{}, false
}

// terrainMap is the map judgement the suites use.
type terrainMap interface {
	terrain
	Standable(p geom.Pt) bool
}

// Fixed test geometry on w01 (data/maps/w01/map.yaml): the east face of
// blk_qh_1 and its (20 m, 100 m) vertex, as in the A05 tests.
var (
	wallApproach = geom.Pt{X: 26000, Y: 80000}
	wallBehind   = geom.Pt{X: 2000, Y: 80000}
	wallCorner   = geom.Pt{X: 20000, Y: 100000}
)

// illegalMoveSuite: SEC-001 over speed, burst displacement, coordinate
// jump; SEC-002 through a wall and across a corner; SEC-007 an extra slack
// on every segment. Reported positions only ever come from MoveIntent /
// MoveStop, as a cheating client would send them.
func illegalMoveSuite(ctx context.Context, e *env, s *session) ([]caseResult, error) {
	open, err := openGroundCases(ctx, e, s)
	if err != nil {
		return open, err
	}
	walls, err := wallCases(ctx, e, s)
	out := append(open, walls...)
	if err != nil {
		return out, err
	}
	if err := s.walkTo(ctx, e, geom.Pt{X: 40000, Y: 100000}); err != nil {
		return out, err
	}
	if err := s.resync(ctx); err != nil {
		return out, err
	}
	// Slack per segment: every 100 ms the legal distance plus the bucket's
	// one-off slack again.
	step, slack := s.st.speed*suiteTick.Milliseconds()/1000, int64(e.antiCheat.MoveBucketSlack)
	r, err := s.cheat(ctx, "SEC-007 slack per segment", []pb.CorrectionReason{reasonBudget, reasonJump}, suiteTick, 80,
		func(i int, t geom.Pt) geom.Pt { p := east(t, int64(i+1)*(step+slack)); s.sendStop(p, 0); return p })
	return append(out, r), err
}

// suiteTick is the report interval of the timed cheats.
const suiteTick = 100 * time.Millisecond

func east(p geom.Pt, d int64) geom.Pt { return geom.Pt{X: p.X + d, Y: p.Y} }

// openGroundCases are the SEC-001 cases in open ground east of the camp.
func openGroundCases(ctx context.Context, e *env, s *session) ([]caseResult, error) {
	legit := s.st.speed * suiteTick.Milliseconds() / 1000 // mm per 100 ms at full speed
	if err := s.walkTo(ctx, e, geom.Pt{X: 60000, Y: 40000}); err != nil {
		return nil, err
	}
	if err := s.resync(ctx); err != nil {
		return nil, err
	}
	var out []caseResult
	// Over speed: twice the move speed, one report per 100 ms.
	r, err := s.cheat(ctx, "SEC-001 over speed", []pb.CorrectionReason{reasonBudget, reasonJump}, suiteTick, 60,
		func(i int, t geom.Pt) geom.Pt { p := east(t, int64(i+1)*2*legit); s.sendStop(p, 0); return p })
	if out = append(out, r); err != nil {
		return out, err
	}
	// Burst: hold 800 ms, then send at once the reports of 1.6 s of legal
	// walking (more than the bucket holds).
	r, err = s.cheat(ctx, "SEC-001 burst displacement", []pb.CorrectionReason{reasonBudget, reasonJump}, 0, 1,
		func(_ int, t geom.Pt) geom.Pt {
			time.Sleep(800 * time.Millisecond)
			for k := int64(1); k <= 16; k++ {
				s.sendStop(east(t, k*legit), 0)
			}
			return east(t, 16*legit)
		})
	if out = append(out, r); err != nil {
		return out, err
	}
	// Coordinate jump: 30 m at once.
	r, err = s.cheat(ctx, "SEC-001 coordinate jump", []pb.CorrectionReason{reasonJump}, 0, 1,
		func(_ int, t geom.Pt) geom.Pt { p := east(t, 30000); s.sendStop(p, 0); return p })
	return append(out, r), err
}

// wallCases are the SEC-002 cases at blk_qh_1.
func wallCases(ctx context.Context, e *env, s *session) ([]caseResult, error) {
	if err := s.walkTo(ctx, e, wallApproach); err != nil {
		return nil, err
	}
	if err := s.resync(ctx); err != nil {
		return nil, err
	}
	var out []caseResult
	// Through the wall: a path whose only segment crosses blk_qh_1.
	r, err := s.cheat(ctx, "SEC-002 through wall", []pb.CorrectionReason{reasonBlocked}, 0, 1,
		func(_ int, t geom.Pt) geom.Pt { s.sendPath([]geom.Pt{wallBehind}, t); return wallBehind })
	if out = append(out, r); err != nil {
		return out, err
	}
	a, b, ok := cornerCut(e.nv.m, wallCorner)
	if !ok {
		return out, errors.New("找不到切角线段")
	}
	if err := s.walkTo(ctx, e, a); err != nil {
		return out, err
	}
	if err := s.resync(ctx); err != nil {
		return out, err
	}
	r, err = s.cheat(ctx, "SEC-002 across corner", []pb.CorrectionReason{reasonBlocked}, 0, 1,
		func(_ int, t geom.Pt) geom.Pt { s.sendPath([]geom.Pt{b}, t); return b })
	return append(out, r), err
}

// walkTo walks legally to p (path intents, as the client).
func (s *session) walkTo(ctx context.Context, e *env, p geom.Pt) error {
	var mv mover
	if !mv.start(s, e.nv, p, time.Now()) {
		return fmt.Errorf("到 %v 没有路", p)
	}
	t := time.NewTicker(thinkEvery)
	defer t.Stop()
	end := time.After(2 * time.Minute)
	seen := len(s.corrections)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-end:
			return fmt.Errorf("走到 %v 超时，停在 %v", p, s.st.pos)
		case m := <-s.c.in:
			s.handle(m)
		case <-s.c.closed:
			return fmt.Errorf("%w: %v", errConnClosed, s.c.closeErr())
		case now := <-t.C:
			if len(s.corrections) != seen {
				seen = len(s.corrections)
				mv.moving = false
				if !mv.start(s, e.nv, p, now) {
					return fmt.Errorf("纠正后到 %v 没有路", p)
				}
			}
			if mv.advance(s, now) {
				return nil
			}
		}
	}
}

// weakNetSuite reconnects with 300 ms one-way delay and the given loss on
// the uplink (s.cfg) and walks the route by direction intents for d,
// returning the movement rejections by reason.
func weakNetSuite(ctx context.Context, e *env, s *session, d time.Duration) (map[string]int64, error) {
	s.closeConn()
	if err := s.pump(ctx, 500*time.Millisecond); err != nil && !errors.Is(err, errConnClosed) {
		return nil, err
	}
	if err := s.connectRetry(ctx, true); err != nil {
		return nil, err
	}
	b := newBrain("route", true, e.nv, s.cfg.seed, 1)
	err := drive(ctx, s, b, d, func() bool { return false })
	if err != nil && !strings.HasPrefix(err.Error(), "timeout") {
		return nil, err
	}
	out := map[string]int64{}
	for k, v := range s.stats.summary().Counters {
		if r, ok := strings.CutPrefix(k, "correction."); ok {
			if r == "LAG" || isRejection(pb.CorrectionReason(pb.CorrectionReason_value["CORRECTION_REASON_"+r])) {
				out[r] = v
			}
		}
	}
	return out, nil
}

// connectRetry connects, waiting out a character still leaving the world
// after the previous connection (AUTH_CHARACTER_SETTLING, lease held).
func (s *session) connectRetry(ctx context.Context, resume bool) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = s.connect(ctx, resume); err == nil {
			return nil
		}
		switch errCode(err) {
		case pb.ErrorCode_ERROR_CODE_AUTH_CHARACTER_SETTLING, pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD,
			pb.ErrorCode_ERROR_CODE_CHARACTER_ONLINE:
			sleepCtx(ctx, time.Second)
			continue
		}
		return err
	}
	return err
}

// overrateResult is one SEC-005 flood.
type overrateResult struct {
	Sent        int
	RateLimited int64
	Disconnect  pb.ErrorCode
	After       time.Duration
}

// overrateSuite floods one command class above its bucket (but below the
// connection's total rate) until the server disconnects (SEC-005).
func overrateSuite(ctx context.Context, s *session, class string) (overrateResult, error) {
	var r overrateResult
	select {
	case <-s.c.closed:
		if err := s.connectRetry(ctx, false); err != nil {
			return r, err
		}
	default:
	}
	if err := s.resync(ctx); err != nil {
		return r, err
	}
	limited := s.stats.counters["error.RATE_LIMITED"]
	s.noProbe = true
	defer func() { s.noProbe = false }()
	every := 22 * time.Millisecond // 45/s: over the MOVE and CAST buckets, under net.ws_max_msgs_per_s
	start := time.Now()
	t := time.NewTicker(every)
	defer t.Stop()
	deadline := time.After(30 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return r, ctx.Err()
		case <-deadline:
			r.RateLimited = s.stats.counters["error.RATE_LIMITED"] - limited
			return r, nil
		case m := <-s.c.in:
			s.handle(m)
		case <-s.c.closed:
			s.drain()
			r.Disconnect, r.After = s.disconnected, time.Since(start)
			r.RateLimited = s.stats.counters["error.RATE_LIMITED"] - limited
			return r, nil
		case <-t.C:
			if class == classMove {
				s.sendStop(s.st.pos, 0)
			} else {
				s.submitSkill(s.st.basicSkill, 0)
			}
			r.Sent++
		}
	}
}
