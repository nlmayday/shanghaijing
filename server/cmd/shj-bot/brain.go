package main

import (
	"math/rand/v2"
	"sync"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata/nav"
)

// Bot tuning (engineering values of the test tool, not gameplay numbers).
const (
	// collinearEpsMm matches web/src/world/predict/predict-config.json.
	collinearEpsMm = 10
	// attackMarginMm keeps the bot this far inside the basic attack range.
	attackMarginMm = 600
	// aggroRadiusMm: monsters farther than this are ignored while roaming.
	aggroRadiusMm = 30000
	// repathMoveMm: re-plan when the target moved this far from the goal.
	repathMoveMm = 1500
	// castMarginMs waits this much past a cooldown's end before casting.
	castMarginMs = 80
	// thinkEvery is how often the bot decides.
	thinkEvery = 50 * time.Millisecond
	// directionResend is the least gap between two sends of an unchanged
	// direction. The gateway's MOVE bucket is 20 per second (burst 30,
	// anti_cheat_rules.rate_buckets); resending every think step (20 Hz) used
	// it all up and got moves dropped. The server's budget and deviation
	// checks do not need per-tick reports. A bot parameter, not game data.
	directionResend = 200 * time.Millisecond
)

// navigator plans legal paths on the map; one finder is shared by all
// bots of a process (its scratch buffers are a few MB).
type navigator struct {
	m  *mapdata.Map
	mu sync.Mutex
	f  *nav.Finder
}

func newNavigator(m *mapdata.Map) *navigator {
	return &navigator{m: m, f: nav.NewFinder(nav.NewMesh(m))}
}

// path is a legal polyline from a to b without a, or nil.
func (n *navigator) path(a, b geom.Pt) []geom.Pt {
	n.mu.Lock()
	defer n.mu.Unlock()
	p, err := n.f.Path(a, b, nil)
	if err != nil || len(p) < 2 {
		return nil
	}
	return append([]geom.Pt(nil), p[1:]...)
}

// mover follows a path the way the client predictor does (P1-C06): the
// simplified path goes out in segments of at most path_max_points; the next
// segment is sent the moment the previous one ends, MoveStop only at the
// very end; every intent reports the predicted position. In direction mode
// (joystick/WASD) each leg is a direction intent, changed at each corner at
// once (one message per think step, however many corners) and resent while
// walking no more often than directionResend (the gateway MOVE rate limit).
type mover struct {
	direction bool
	moving    bool
	goal      geom.Pt
	segs      [][]geom.Pt
	from      geom.Pt
	started   time.Time
	// sentAt is when the last direction intent went out (a change or a
	// resend); resends wait directionResend after it.
	sentAt time.Time
}

func (mv *mover) start(s *session, nv *navigator, goal geom.Pt, now time.Time) bool {
	raw := nv.path(s.st.pos, goal)
	if raw == nil {
		mv.moving = false
		return false
	}
	simple := simplifyPath(nv.m, s.st.pos, raw, collinearEpsMm)
	if mv.direction {
		mv.segs = mv.segs[:0]
		for _, w := range simple {
			mv.segs = append(mv.segs, []geom.Pt{w})
		}
	} else {
		mv.segs = segments(simple, s.pathMax)
	}
	mv.goal, mv.moving = goal, true
	mv.begin(s, now)
	return true
}

func (mv *mover) begin(s *session, now time.Time) {
	mv.from, mv.started = s.st.pos, now
	if mv.direction {
		mv.sentAt = now
		s.sendDirection(facing(s.st.pos, mv.segs[0][0]), s.st.pos, false)
		return
	}
	s.sendPath(mv.segs[0], s.st.pos)
}

// advance moves the predicted position; it returns true on arrival.
func (mv *mover) advance(s *session, now time.Time) bool {
	if !mv.moving {
		return false
	}
	d := s.st.speed * now.Sub(mv.started).Milliseconds() / 1000
	pos, done := walkAlong(mv.from, mv.segs[0], d)
	s.st.pos = pos
	if !done {
		if mv.direction && now.Sub(mv.sentAt) >= directionResend {
			mv.sentAt = now
			s.sendDirection(facing(mv.from, mv.segs[0][0]), pos, true)
		}
		return false
	}
	mv.segs = mv.segs[1:]
	if len(mv.segs) > 0 {
		mv.begin(s, now)
		return false
	}
	mv.moving = false
	s.sendStop(pos, facing(mv.from, pos))
	return true
}

// halt stops where the bot is.
func (mv *mover) halt(s *session) {
	if mv.moving {
		mv.moving = false
		s.sendStop(s.st.pos, facing(mv.from, s.st.pos))
	}
}

// brain chooses what a bot does each think step.
type brain struct {
	behavior     string // "hunt" or "route"
	nv           *navigator
	rng          *rand.Rand
	mv           mover
	route        []geom.Pt
	next         int
	target       uint64
	respawnAsked time.Time
	// basicInterval is the class's base attack interval (the basic
	// attack's cooldown); 0 when unknown.
	basicInterval time.Duration
}

func newBrain(behavior string, direction bool, nv *navigator, seed uint64, start int) *brain {
	b := &brain{behavior: behavior, nv: nv, rng: rand.New(rand.NewPCG(seed, seed+1)), mv: mover{direction: direction}}
	for _, c := range nv.m.SpawnCircles() {
		if c.Enabled {
			b.route = append(b.route, c.Center)
		}
	}
	for _, r := range nv.m.RespawnPoints() {
		b.route = append(b.route, r.Center)
	}
	if len(b.route) > 0 {
		b.next = start % len(b.route)
	}
	return b
}

// think is one decision step.
func (b *brain) think(s *session, now time.Time) {
	if !s.st.alive() {
		b.mv.moving, b.target = false, 0
		if s.st.respawnableAt <= s.serverNowMs() && now.Sub(b.respawnAsked) > time.Second {
			s.requestRespawn()
			s.stats.count("respawn.requested")
			b.respawnAsked = now
		}
		return
	}
	if s.castLocked(now) {
		return
	}
	if b.behavior == "hunt" && b.hunt(s, now) {
		return
	}
	if b.mv.advance(s, now) {
		b.next = (b.next + 1) % len(b.route)
	}
	if !b.mv.moving && len(b.route) > 0 {
		goal := b.jitter(b.route[b.next])
		if !b.mv.start(s, b.nv, goal, now) {
			b.next = (b.next + 1) % len(b.route)
		}
	}
}

// jitter spreads bots over a few metres around a route point.
func (b *brain) jitter(p geom.Pt) geom.Pt {
	for i := 0; i < 8; i++ {
		q := geom.Pt{X: p.X + int64(b.rng.IntN(8001)) - 4000, Y: p.Y + int64(b.rng.IntN(8001)) - 4000}
		if b.nv.m.Standable(q) {
			return q
		}
	}
	return p
}

// hunt chases and attacks the nearest monster; false when there is none
// close enough (the bot roams instead).
func (b *brain) hunt(s *session, now time.Time) bool {
	id, ok := s.st.nearestMonster()
	if !ok {
		b.target = 0
		return false
	}
	m := s.st.entities[id]
	if geom.Dist2(s.st.pos, m.pos) > aggroRadiusMm*aggroRadiusMm {
		b.target = 0
		return false
	}
	b.target = id
	reach := s.st.basicRange - attackMarginMm
	if reach < 500 {
		reach = 500
	}
	if geom.Dist2(s.st.pos, m.pos) <= reach*reach {
		b.mv.halt(s)
		b.attack(s, id)
		return true
	}
	if b.mv.moving && geom.Dist2(b.mv.goal, m.pos) > repathMoveMm*repathMoveMm {
		b.mv.halt(s)
	}
	b.mv.advance(s, now)
	if !b.mv.moving {
		b.mv.start(s, b.nv, m.pos, now)
	}
	return true
}

// castAnswerTimeout drops a cast that got neither CastStarted nor an
// error (counted as an error).
const castAnswerTimeout = 3 * time.Second

// attack casts the basic attack at monster id. It sends nothing, and
// clears the target so the next step picks another, when id left the
// bot's view, died or was already refused; and it holds (the caller walks
// closer) while the target is outside the safe cast reach.
func (b *brain) attack(s *session, id uint64) {
	m := s.castTarget(id)
	if m == nil {
		b.target = 0
		return
	}
	for seq, t := range s.pendingCast {
		if time.Since(t) > castAnswerTimeout {
			delete(s.pendingCast, seq)
			s.stats.count("error.cast_unanswered")
		}
	}
	if !withinCastReach(s.st.pos, m.pos, s.st.basicRange) {
		return
	}
	if s.st.basicSkill == "" || len(s.pendingCast) > 0 {
		return
	}
	if !s.st.skillReady(s.st.basicSkill, s.serverNowMs()) {
		return // cooldown or recovery: sent now, the server would buffer it
	}
	if time.Now().Before(s.retryAt) {
		return
	}
	if !s.lastBasicAt.IsZero() && time.Since(s.lastBasicAt) < b.basicInterval+castMarginMs*time.Millisecond {
		return
	}
	s.submitSkillVia(castPathAuto, s.st.basicSkill, id)
}

// correct re-plans after a position correction: the predicted position
// was replaced by the server's (state.applyTick), the old path is void.
func (b *brain) correct(s *session, now time.Time) {
	if b.mv.moving {
		goal := b.mv.goal
		b.mv.moving = false
		b.mv.start(s, b.nv, goal, now)
	}
}
