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
// budget, so adoption costs nothing more.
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
// change says the intent changes the motion.
func (g *Guard) Check(r *GuardRules, now num.Millis, speed int64, pos, rep geom.Pt, change bool) Verdict {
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
	if seg > g.budget.Balance() {
		v := Verdict{From: from, To: rep, Allowed: g.budget.Balance(), Actual: seg, SinceAccept: now - g.lastAccept}
		return g.reject(r, now, speed, pos, v)
	}
	g.budget.TrySpend(seg)
	g.claim, g.lastAccept = rep, now
	if chosen >= 0 {
		g.anchors.taken(chosen)
	}
	return g.deviation(r, pos, rep, change, now)
}

// deviation compares an accepted claim with the authority's recent path.
func (g *Guard) deviation(r *GuardRules, pos, rep geom.Pt, change bool, now num.Millis) Verdict {
	near, d2, at := g.path.nearest(rep)
	if d2 <= r.Correction*r.Correction {
		if g.state == afterPlacement {
			g.state = inSync
		}
		v := Verdict{From: near, To: rep}
		if rewind := max(g.path.last().at-at, 0); change && rewind <= r.Lag {
			v.Adopt, v.Rewind = true, rewind
			g.path.add(rep, at)
		}
		return v
	}
	if g.state != inSync {
		return Verdict{} // a correction or placement is on its way
	}
	g.resync(r, afterCorrection, pos, now)
	return Verdict{Reason: pb.CorrectionReason_CORRECTION_REASON_DRIFT, From: near, To: rep, Actual: ceilSqrt(d2)}
}

func (g *Guard) reject(r *GuardRules, now num.Millis, speed int64, pos geom.Pt, v Verdict) Verdict {
	v.Rejected = true
	switch {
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
