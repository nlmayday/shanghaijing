package move

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The guard checks the coordinates a client submits (MoveIntent and
// MoveStop reported_position; P1-A04, 05_technology/01 §8.1). The server
// moves the entity itself from intents (Mover); a reported position is the
// client's claim of where its prediction is, checked twice:
//
//  1. Displacement budget, on the client's own track: the segment from the
//     last accepted claim to this one is a client-submitted displacement.
//     The bucket refills by server time, so claims held back by the network
//     and arriving together are not rejected (“预算按服务端时间而不是相邻两包
//     的到达间隔计算”). A segment longer than the balance is rejected —
//     JUMP when longer than even a full bucket, BUDGET otherwise, LAG (not
//     a violation) when the last accepted claim is over lag_threshold_ms
//     old — and the player is pulled back to the authority.
//  2. Deviation from the authority's recent path: the tick positions of the
//     last two lag_threshold_ms joined in order. An honest client reports a
//     point the server passed one uplink delay earlier (right after a
//     correction, plus the downlink delay); delays up to lag_threshold_ms
//     each way are network (§8.1), so the distance to that path is the
//     deviation, latency excluded. Beyond client_correction_m the client
//     is corrected (DRIFT, not a violation, P1-A05).
//
// After a correction or a server placement (teleport, respawn, skill
// displacement — never charged) the client keeps claiming from its old
// track until the correction reaches it, then from where it was put; a
// claim may start from either (the last few correction points are kept
// however long the client stays idle in between), and for one round trip
// no second DRIFT correction is sent. Claims never move the authority, so
// starting a claim from an old correction point gains nothing.
//
// At a change of motion (new direction, stop, polyline) whose claim lies on
// the recorded path no more than lag_threshold_ms back, the new leg starts
// at the claim and runs the rewound time at once (Verdict.Adopt, Rewind):
// the client turned there one latency ago; starting anywhere else leaves
// the two paths parallel and drifting. The claim already went through the
// budget and the path check, so adoption costs nothing more. The rewound
// time is read off the path since the previous adopted turn point only
// (the latest of equally close points), never off the overshoot the client
// already left: that would count a standstill as walking time.
//
// After the budget a claimed segment is checked against the map (P1-A05):
// outside it is OUT_OF_BOUNDS, through or into a blocker BLOCKED, both
// rejections counted like the budget's.
//
// Non-LAG rejections enter the speed windows; reaching a window's count
// raises a signal or a disconnect request, never a ban (auto_punish=false).

// Verdict is the outcome of checking one reported position.
type Verdict struct {
	// Reason is the correction to send; 0 when none.
	Reason pb.CorrectionReason
	// Rejected: the segment was rejected (security.movement.rejected).
	Rejected bool
	// Violation: a non-LAG rejection, counted in the speed windows.
	Violation bool
	// Signal and Disconnect: a speed window reached its count.
	Signal, Disconnect bool
	// From is where the checked segment starts (the previous claim for the
	// budget, the nearest authoritative point for a deviation); To is the
	// reported position.
	From, To geom.Pt
	// Allowed is the balance, Actual the segment length (mm, rounded up).
	Allowed, Actual int64
	// SinceAccept is the server time since the last accepted claim.
	SinceAccept num.Millis
	// Adopt: the intent changes the motion and its leg starts at To.
	Adopt bool
	// Rewind is how far back in server time To lies on the recorded path;
	// the new leg runs that long at once (no time lost).
	Rewind num.Millis
}

type resync uint8

const (
	inSync resync = iota
	afterCorrection
	afterPlacement
)

// Guard is one player's movement check state. The zero value is not ready;
// Init starts it. Only the map loop touches it.
type Guard struct {
	ready      bool
	budget     Budget
	path       trail
	claim      geom.Pt // last accepted claim (the client's track)
	lastAccept num.Millis
	state      resync
	stateUntil num.Millis
	anchors    anchors // where the client was put and has not yet claimed from
	windows    windows
	legFrom    uint64 // trail index of the latest adopted turn point
}

// maxAnchors bounds the corrections a guard tracks in flight at once; an
// older one is forgotten first.
const maxAnchors = 4

// anchors are the positions of corrections in flight, oldest first.
type anchors struct {
	at [maxAnchors]geom.Pt
	n  int
}

func (a *anchors) add(p geom.Pt) {
	if a.n == maxAnchors {
		copy(a.at[:], a.at[1:])
		a.n--
	}
	a.at[a.n] = p
	a.n++
}

// taken drops the anchors older than i: a claim from correction i means
// the client applied it, so it applied every earlier one too. Anchor i
// itself stays, since a claim from the old track can pass near it before
// the correction arrives.
func (a *anchors) taken(i int) {
	copy(a.at[:], a.at[i:a.n])
	a.n -= i
}

// Ready reports whether Init has run.
func (g *Guard) Ready() bool { return g.ready }

// Init starts the guard at pos with a full bucket. It allocates the ring
// buffers once; nothing after it allocates.
func (g *Guard) Init(r *GuardRules, pos geom.Pt, now num.Millis, speed int64) {
	// Twice History: room for the turn points adoption adds between ticks.
	*g = Guard{ready: true, path: newTrail(2 * r.History), claim: pos, lastAccept: now, windows: newWindows(r)}
	g.budget.Reset(r.Budget, now, speed)
	g.path.add(pos, now)
}

// Record adds the authoritative position at server time at.
func (g *Guard) Record(pos geom.Pt, at num.Millis) { g.path.add(pos, at) }

// Placed handles a server-initiated move (teleport, respawn, skill
// displacement): nothing is charged, the recent path restarts at pos, and
// for a round trip claims from the old place are neither corrected nor,
// when they continue the old track, rejected.
func (g *Guard) Placed(r *GuardRules, pos geom.Pt, now num.Millis) {
	g.path.reset()
	g.path.add(pos, now)
	g.legFrom = 0
	g.resync(r, afterPlacement, pos, now)
}

func (g *Guard) resync(r *GuardRules, s resync, at geom.Pt, now num.Millis) {
	g.state, g.stateUntil = s, now+2*r.Lag
	g.anchors.add(at)
}

// Balance is the bucket balance (mm), for tests and the test range.
func (g *Guard) Balance() int64 { return g.budget.Balance() }

// Check validates a client-submitted coordinate rep at server time now with
// the entity's authoritative speed (mm/s) and authoritative position pos.
// change says the intent changes the motion. terr is the map the claimed
// segment is checked against (P1-A05); nil skips that check.
func (g *Guard) Check(r *GuardRules, now num.Millis, speed int64, pos, rep geom.Pt, change bool, terr Terrain) Verdict {
	g.budget.Refill(r.Budget, now, speed)
	if g.state != inSync && now >= g.stateUntil {
		g.state = inSync
	}
	from, seg2, chosen := g.claim, geom.Dist2(g.claim, rep), -1
	for i := 0; i < g.anchors.n; i++ {
		if d := geom.Dist2(g.anchors.at[i], rep); d < seg2 {
			from, seg2, chosen = g.anchors.at[i], d, i
		}
	}
	seg := ceilSqrt(seg2)
	v := Verdict{From: from, To: rep, Allowed: g.budget.Balance(), Actual: seg, SinceAccept: now - g.lastAccept}
	if seg > v.Allowed {
		return g.reject(r, now, speed, pos, v, 0)
	}
	near, d2 := g.path.nearest(rep)
	if reason := pathReason(terr, from, near, rep); reason != 0 {
		return g.reject(r, now, speed, pos, v, reason)
	}
	g.budget.TrySpend(seg)
	g.claim, g.lastAccept = rep, now
	if chosen >= 0 {
		g.anchors.taken(chosen)
	}
	return g.deviation(r, pos, rep, change, now, near, d2)
}

// pathReason checks a claimed segment against the map after the budget
// (05_technology/01 §8.1 “路径”, P1-A05): a claim outside the map is
// OUT_OF_BOUNDS; one inside a blocker, or reached from neither the previous
// claim nor the nearest authoritative point without touching a blocker,
// is BLOCKED. Allowing either start keeps a claim just past a corner the
// client walked round (whose chord from the previous claim may clip the
// corner) from counting as cutting it.
func pathReason(terr Terrain, from, near, rep geom.Pt) pb.CorrectionReason {
	if terr == nil {
		return 0
	}
	size := terr.Size()
	switch {
	case rep.X < 0 || rep.Y < 0 || rep.X > size.X || rep.Y > size.Y:
		return pb.CorrectionReason_CORRECTION_REASON_OUT_OF_BOUNDS
	case !terr.Standable(rep) || (terr.SegmentBlocked(from, rep) && terr.SegmentBlocked(near, rep)):
		return pb.CorrectionReason_CORRECTION_REASON_BLOCKED
	}
	return 0
}

// deviation compares an accepted claim with the authority's recent path
// (near is its nearest point, d2 the squared distance).
func (g *Guard) deviation(r *GuardRules, pos, rep geom.Pt, change bool, now num.Millis, near geom.Pt, d2 int64) Verdict {
	if d2 <= r.Correction*r.Correction {
		if g.state == afterPlacement {
			g.state = inSync
		}
		v := Verdict{From: near, To: rep}
		if !change {
			return v
		}
		// The rewind is measured on the path since the latest adopted turn
		// point only: the stretch before it is a leg the client already
		// left (the server's overshoot past a turn or stop), and taking the
		// time from it would count the server's standstill since as walking
		// time, put the server ahead, and grow with every stop and start.
		at := g.path.latestFrom(rep, g.legFrom)
		if rewind := max(g.path.last().at-at, 0); rewind <= r.Lag {
			v.Adopt, v.Rewind = true, rewind
			g.path.add(rep, at)
			g.legFrom = g.path.lastIndex()
		}
		return v
	}
	if g.state != inSync {
		return Verdict{} // a correction or placement is on its way
	}
	g.resync(r, afterCorrection, pos, now)
	return Verdict{Reason: pb.CorrectionReason_CORRECTION_REASON_DRIFT, From: near, To: rep, Actual: ceilSqrt(d2)}
}

// reject rejects a claimed segment and pulls the player back: for reason
// (a path check), or when 0 for the budget (LAG, JUMP or BUDGET).
func (g *Guard) reject(r *GuardRules, now num.Millis, speed int64, pos geom.Pt, v Verdict, reason pb.CorrectionReason) Verdict {
	v.Rejected = true
	switch {
	case reason != 0:
		v.Reason = reason
	case v.SinceAccept > r.Lag:
		v.Reason = pb.CorrectionReason_CORRECTION_REASON_LAG
	case v.Actual > r.Budget.Cap(speed):
		v.Reason = pb.CorrectionReason_CORRECTION_REASON_JUMP
	default:
		v.Reason = pb.CorrectionReason_CORRECTION_REASON_BUDGET
	}
	g.resync(r, afterCorrection, pos, now)
	if v.Reason != pb.CorrectionReason_CORRECTION_REASON_LAG {
		v.Violation = true
		v.Signal, v.Disconnect = g.windows.count(r, now)
	}
	return v
}
