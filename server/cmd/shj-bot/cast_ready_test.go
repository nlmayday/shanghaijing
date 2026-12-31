package main

import (
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// readySession is castSession with a basic attack whose SkillDisplay
// carries a 1 s cooldown, a live connection to send on, and the bot on top
// of monster 21.
func readySession(t *testing.T) *session {
	t.Helper()
	w := snapshotFixture()
	w.Self.Skills[0].CooldownMs = 1000
	var st worldState
	st.applySnapshot(w, 100)
	st.pos = geom.Pt{X: 30000, Y: 25000}
	return &session{st: st, pendingCast: map[uint32]time.Time{}, castReq: map[string]uint32{}, stats: newStats(),
		c: &conn{out: make(chan outbound, sendQueue), in: make(chan inbound, 1), closed: make(chan struct{}), sentAt: map[uint64]time.Time{}}}
}

// ownCast is the CastStarted the server sends for the bot's own cast that
// began at startMs (server Unix ms).
func ownCast(skill string, startMs int64, commitMs, recoveryMs uint32) *pb.WorldEvent {
	return &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: &pb.CastStarted{
		CasterEntityId: 7, SkillId: skill, CastSeq: 1, CommitAtMs: commitMs, RecoveryMs: recoveryMs,
		CommitAtUnixMs:    startMs + int64(commitMs),
		RecoveryEndUnixMs: startMs + int64(commitMs) + int64(recoveryMs)}}}
}

// After its own CastStarted the skill is on cooldown (start + the
// SkillDisplay's cooldown_ms) and the bot is action-locked until the
// recovery end; brain.attack sends nothing then, and sends once both end.
func TestAttackWaitsForCooldownAndRecovery(t *testing.T) {
	s := readySession(t)
	now := s.serverNowMs()
	s.st.applyEvent(ownCast("qmj_basic", now, 100, 300)) // recovery ends now+400, cooldown now+1000
	b := &brain{target: 21}

	b.attack(s, 21)
	if len(s.pendingCast) != 0 {
		t.Fatalf("cast sent during recovery/cooldown: pending %d", len(s.pendingCast))
	}
	if s.st.skillReady("qmj_basic", now+500) {
		t.Fatal("ready after recovery but still on cooldown")
	}
	if s.st.skillReady("qmj_basic", now+300) {
		t.Fatal("ready during recovery")
	}
	if !s.st.skillReady("qmj_basic", now+1000+castMarginMs) {
		t.Fatal("not ready after cooldown and recovery")
	}

	// Cooldown over (shift the local clock instead of sleeping).
	s.clockOff = 1100 * time.Millisecond
	b.attack(s, 21)
	if len(s.pendingCast) != 1 {
		t.Fatalf("no cast once ready: pending %d", len(s.pendingCast))
	}
}

// The action lock is not per skill: during recovery no skill is ready.
func TestActionLockBlocksOtherSkills(t *testing.T) {
	s := readySession(t)
	now := s.serverNowMs()
	s.st.applyEvent(ownCast("other", now, 100, 900))
	if s.st.skillReady("another", now+500) {
		t.Fatal("a different skill is ready during recovery")
	}
	if !s.st.skillReady("another", now+1000+castMarginMs) {
		t.Fatal("a different skill is not ready after recovery")
	}
}

// A server cooldown sync overrides the local estimate.
func TestCooldownSyncOverridesLocalReady(t *testing.T) {
	s := readySession(t)
	now := s.serverNowMs()
	s.st.applyEvent(ownCast("qmj_basic", now, 0, 0))
	s.st.applyEvent(&pb.WorldEvent{Event: &pb.WorldEvent_CooldownSync{CooldownSync: &pb.CooldownSync{
		Cooldowns: []*pb.CooldownEntry{{SkillId: "qmj_basic", ReadyAtUnixMs: now + 200}}}}})
	if !s.st.skillReady("qmj_basic", now+200+castMarginMs) {
		t.Fatal("server ready time not taken")
	}
}

// A late rejection, or one of a cast known to have left before the skill
// was ready, is the server's input buffer firing: buffered_expired, ahead
// of every other class.
func TestClassifyBufferedExpired(t *testing.T) {
	s, c := rejectFixture()
	delete(s.entities, 21) // would be not_in_view
	s.tickHz = 20
	if got := classifyReject(c, s, safeLeft); got != rejectNotInView {
		t.Fatalf("prompt rejection: %q", got)
	}
	c.waited = 101 * time.Millisecond
	if got := classifyReject(c, s, safeLeft); got != rejectBufferedExpired {
		t.Fatalf("late rejection: %q", got)
	}
	c.waited = 100 * time.Millisecond // tick wait plus round trip
	if got := classifyReject(c, s, safeLeft); got == rejectBufferedExpired {
		t.Fatal("two ticks (loop wait plus round trip) is not late")
	}
	c.waited, c.early = 0, true
	if got := classifyReject(c, s, safeLeft); got != rejectBufferedExpired {
		t.Fatalf("early send: %q", got)
	}
}

// handleError measures the wait from the send time and files the class.
func TestHandleErrorLateRejection(t *testing.T) {
	st, c := rejectFixture()
	delete(st.entities, 21)
	st.tickHz = 20
	s := &session{st: *st, stats: newStats(), pendingCast: map[uint32]time.Time{}, castReq: map[string]uint32{}}
	now := time.Now()
	c.sentAt = now.Add(-300 * time.Millisecond)
	s.noteCast("r1", c)
	s.handleError(&pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET}, inbound{env: &pb.Envelope{RequestId: "r1"}, at: now})
	if got := s.stats.counters["castrej.class.SKILL_INVALID_TARGET."+rejectBufferedExpired]; got != 1 {
		t.Fatalf("counters %v", s.stats.counters)
	}
}

func TestRenderBufferedExpired(t *testing.T) {
	run := p2Run()
	run.Total.Counters["castrej.class.SKILL_INVALID_TARGET."+rejectBufferedExpired] = 7
	md := renderP2Report(buildP2Report(run))
	if !strings.Contains(md, "| buffered_expired | 7 |") {
		t.Fatalf("report lacks the class:\n%s", md)
	}
}
