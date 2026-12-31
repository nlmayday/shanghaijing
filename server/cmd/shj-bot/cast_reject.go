package main

import (
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Why the server refused a cast (SKILL_INVALID_TARGET, SKILL_OUT_OF_RANGE),
// judged from what the bot itself knew about the target when the refusal
// arrived. Diagnosis only: nothing here changes who the bot targets.
//
// Safe zones: the bot loads the baked map (env.nv.m, mapdata.Map), so it
// has the exact safe-zone polygons the server tests with (InSafeZone) and
// no proxy is needed. The position tested is the target's last known one
// (appearance or latest move update), which can lag the server by a tick
// or more; a monster that walked into or out of the zone in between is
// misjudged. When no map is attached (session.safeZone nil) the zone
// classes are never assigned and the case falls to "other".

// Reject classes.
const (
	rejectBufferedExpired = "buffered_expired"  // held in the server's input buffer and refused when due, against a view that moved on
	rejectNotInView       = "not_in_view"       // unknown to the bot, or left its view
	rejectDead            = "dead"              // alive=false or HP 0
	rejectTargetSafe      = "in_safe_zone"      // the target's last known position is in a safe zone
	rejectSelfSafe        = "self_in_safe_zone" // the bot stands in a safe zone
	rejectRefusedBefore   = "already_refused"   // an earlier refusal already dropped it, yet it was cast at again
	rejectOther           = "other"
	// A target that left the view before the refusal, by EntityLeft.reason.
	rejectLeftDied      = "left_died" // killed (by anyone) and removed
	rejectLeftRange     = "left_out_of_range"
	rejectLeftDespawned = "left_despawned"
	rejectLeftMap       = "left_map"
)

// leftClass names a refusal whose target left the view, by the leave reason.
func leftClass(r pb.LeaveReason) string {
	switch r {
	case pb.LeaveReason_LEAVE_REASON_DIED:
		return rejectLeftDied
	case pb.LeaveReason_LEAVE_REASON_OUT_OF_RANGE:
		return rejectLeftRange
	case pb.LeaveReason_LEAVE_REASON_DESPAWNED:
		return rejectLeftDespawned
	case pb.LeaveReason_LEAVE_REASON_LEFT_MAP:
		return rejectLeftMap
	}
	return rejectNotInView
}

// Cast paths (who sent the SkillSubmit).
const (
	castPathActor    = "actor.cast"
	castPathSubmit   = "submitSkill"
	castPathSubmitAt = "submitSkillAt"
	castPathAuto     = "auto-attack" // brain.attack: the basic attack
)

// Distance buckets for SKILL_OUT_OF_RANGE: bot-to-target distance at send
// time against the skill's range.
const (
	bucketInRange = "within_range" // dist <= range: the server disagreed anyway
	bucketUpTo125 = "1.00-1.25x"
	bucketUpTo150 = "1.25-1.50x"
	bucketOver150 = "over_1.50x"
	bucketNoRange = "range_or_target_unknown"
)

// castCtx is what the bot knew when it sent a cast.
type castCtx struct {
	target   uint64
	path     string
	skill    string
	rangeMm  int64 // the skill's range, 0 when unknown
	self     geom.Pt
	tgt      geom.Pt
	tgtKnown bool // the target was in the bot's view at send time
	sentAt   time.Time
	early    bool          // sent before the skill was ready or during recovery (the server buffers it)
	waited   time.Duration // send to refusal, set when the refusal arrives
}

// defaultTickMs is the world tick when the snapshot gave no rate.
const defaultTickMs = 50

// lateAfterTicks is how many ticks a refusal may take before it counts as
// buffered: a prompt refusal waits up to one tick for the loop, plus the
// round trip, so one tick would misfile ordinary refusals.
const lateAfterTicks = 2

// tickInterval is one world tick.
func tickInterval(st *worldState) time.Duration {
	if st.tickHz == 0 {
		return defaultTickMs * time.Millisecond
	}
	return time.Second / time.Duration(st.tickHz)
}

// classifyReject names the likeliest reason from the bot's present view.
func classifyReject(c castCtx, st *worldState, safe func(geom.Pt) bool) string {
	e := st.entities[c.target]
	switch {
	case c.early || c.waited > lateAfterTicks*tickInterval(st):
		return rejectBufferedExpired
	case e == nil:
		if r, ok := st.left[c.target]; ok {
			return leftClass(r)
		}
		return rejectNotInView
	case e.dropped:
		return rejectRefusedBefore
	case !e.alive || e.hp <= 0:
		return rejectDead
	case safe != nil && safe(e.pos):
		return rejectTargetSafe
	case safe != nil && safe(st.pos):
		return rejectSelfSafe
	}
	return rejectOther
}

// rangeBucket is the distance bucket of the cast at send time.
func rangeBucket(c castCtx) string {
	if c.rangeMm <= 0 || !c.tgtKnown {
		return bucketNoRange
	}
	d2, r := geom.Dist2(c.self, c.tgt), c.rangeMm
	switch {
	case d2 <= r*r:
		return bucketInRange
	case d2*16 <= r*r*25: // 1.25^2 = 25/16
		return bucketUpTo125
	case d2*4 <= r*r*9: // 1.5^2 = 9/4
		return bucketUpTo150
	}
	return bucketOver150
}

// noteCast remembers the context of the cast request rid, so a refusal of
// it can be classified (and, for INVALID_TARGET, drop the target).
func (s *session) noteCast(rid string, c castCtx) {
	if s.castInfo == nil {
		s.castInfo = map[string]castCtx{}
	}
	s.castInfo[rid] = c
}

// newCastCtx captures the send-time facts.
func (s *session) newCastCtx(path, skill string, target uint64, rangeMm int64) castCtx {
	c := castCtx{target: target, path: path, skill: skill, rangeMm: rangeMm, self: s.st.pos, sentAt: time.Now(),
		early: !s.st.skillReady(skill, s.serverNowMs())}
	if e := s.st.entities[target]; e != nil {
		c.tgt, c.tgtKnown = e.pos, true
	}
	return c
}

// countCastReject writes the per-class counters of one refused cast.
func (s *session) countCastReject(code string, c castCtx) {
	s.stats.count("castrej.class." + code + "." + classifyReject(c, &s.st, s.safeZone))
	s.stats.count("castrej.path." + code + "." + c.path)
	if code == "SKILL_OUT_OF_RANGE" {
		s.stats.count("castrej.dist." + rangeBucket(c))
	}
}
