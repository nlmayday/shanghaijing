// Package move turns movement intents into authoritative positions
// (P1-A03). The client only submits intents (a direction, a polyline, a
// stop); the server moves the entity at its authoritative speed
// (attr.EffectiveMoveSpeed, never a client value) on integer millimetres.
//
// No drift: a motion is a leg (start point, integer direction vector,
// length) plus the exact integer distance travelled on it. Distance is
// kept in micrometres, where speed (mm/s) × Δt (ms) is exact, and the
// position is recomputed from the leg start each step instead of adding
// per-tick deltas, so no rounding error accumulates. Rounding, written out
// (P1-A03 测试先行 1):
//
//   - distance per step: speed_mm_s × Δt_ms micrometres, exact;
//   - leg length: sqrt(|vector|²) in micrometres, rounded to nearest (at
//     most 0.5 µm off per leg; 1000 legs stay under 1 mm);
//   - coordinates on a leg: start + vector × distance / length, each axis
//     rounded half away from zero to whole millimetres; a leg's end is its
//     waypoint exactly, and the overshoot carries into the next leg.
//
// The position budget bucket (P1-A04) and correction (P1-A05) are not here.
package move

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Terrain is the map query movement needs; *mapdata.Map implements it.
type Terrain interface {
	Size() geom.Pt
	Standable(p geom.Pt) bool
	SegmentBlocked(a, b geom.Pt) bool
}

// Walls is the blocker geometry a direction walk slides along;
// *mapdata.Map implements it. WallsNear appends to buf the blocker edges
// (whole millimetres) whose bounding boxes meet the closed box lo–hi; extra
// edges are harmless. A Terrain without it stops at blockers instead.
type Walls interface {
	WallsNear(lo, hi geom.Pt, buf []geom.Seg) []geom.Seg
}

// Lock says whether the entity may move now (DEC-2026-120①: casting or not
// alive locks movement; hard control locks too).
type Lock uint8

// Lock states.
const (
	Free    Lock = iota
	Casting      // in a skill's windup
	Locked       // action-locked by a control state
	Dead         // not alive
)

// Outcome is what happened to one intent.
type Outcome uint8

// Intent outcomes.
const (
	Accepted Outcome = iota + 1
	// Stale: the sequence number is not newer than one already seen; the
	// intent was dropped without effect (out-of-order arrival).
	Stale
	// Rejected: nothing of the intent was applied; Reason says why.
	Rejected
	// Partial: a polyline whose segments up to RejectedFrom were accepted
	// and run; from that segment on it was rejected for Reason.
	Partial
)

// Result is the outcome of one intent, for the correction downlink (A05,
// A07): Reason maps to PositionCorrection.reason, LastAccepted to
// last_accepted_seq.
type Result struct {
	Outcome Outcome
	Reason  pb.CorrectionReason
	// Code is the error returned to the sender when the intent is
	// malformed (PROTOCOL_VIOLATION for too many waypoints, DEC-2026-129).
	Code         pb.ErrorCode
	RejectedFrom int // first rejected waypoint index (Partial)
	LastAccepted uint32
}

type mode uint8

const (
	idle mode = iota
	walkDirection
	walkPath
)

// MaxFacing is the exclusive upper bound of a facing in millidegrees.
const MaxFacing = 360000

// Mover is one entity's authoritative position and motion. The zero value
// is not ready; use NewMover. Only the map loop touches it.
type Mover struct {
	pos    geom.Pt
	facing uint32
	mode   mode

	legStart geom.Pt
	legVec   geom.Pt
	legLen   int64   // micrometres
	legDist  int64   // micrometres travelled on the leg
	legOff   geom.Pt // micrometres the wall slides put the entity off the leg
	path     []geom.Pt
	pathNext int        // index of the waypoint after the current leg's end
	walls    []geom.Seg // scratch for WallsNear

	seen, accepted uint32
	lastAt         num.Millis
}

// NewMover places an entity at pos facing facing (millidegrees), with its
// step clock at at.
func NewMover(pos geom.Pt, facing uint32, at num.Millis) Mover {
	return Mover{pos: pos, facing: facing % MaxFacing, lastAt: at}
}

// Pos is the authoritative position (integer millimetres).
func (m *Mover) Pos() geom.Pt { return m.pos }

// Facing is the facing in millidegrees, [0, 360000).
func (m *Mover) Facing() uint32 { return m.facing }

// Moving reports whether a motion is in progress.
func (m *Mover) Moving() bool { return m.mode != idle }

// LastAccepted is the highest accepted intent sequence number.
func (m *Mover) LastAccepted() uint32 { return m.accepted }

// ResetSeq forgets the intent sequence (a new connection restarts at 1).
func (m *Mover) ResetSeq() { m.seen, m.accepted = 0, 0 }

// Place moves the entity to p at once and stops it (server teleport,
// respawn). It does not touch the intent sequence.
func (m *Mover) Place(p geom.Pt) {
	m.halt()
	m.pos = p
}

// stale marks seq seen and reports whether it is not newer than the last
// seen one.
func (m *Mover) stale(seq uint32) bool {
	if seq <= m.seen {
		return true
	}
	m.seen = seq
	return false
}

func (m *Mover) result(o Outcome, reason pb.CorrectionReason, from int) Result {
	if o == Accepted || o == Partial {
		m.accepted = m.seen
	}
	return Result{Outcome: o, Reason: reason, RejectedFrom: from, LastAccepted: m.accepted}
}

// lockReason maps a lock to its correction reason.
func lockReason(l Lock) pb.CorrectionReason {
	if l == Dead {
		return pb.CorrectionReason_CORRECTION_REASON_DEAD
	}
	return pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED
}

func (m *Mover) halt() {
	m.mode = idle
	m.path = m.path[:0]
	m.pathNext = 0
	m.legDist = 0
}

// Stop handles MoveStop: the entity stops where the server has it and
// turns to facing. Stopping is allowed under any lock.
func (m *Mover) Stop(seq, facing uint32) Result {
	if m.stale(seq) {
		return Result{Outcome: Stale, LastAccepted: m.accepted}
	}
	m.halt()
	m.facing = facing % MaxFacing
	return m.result(Accepted, 0, 0)
}

// IsStale reports whether seq is not newer than one already seen (the
// intent would be dropped). It changes nothing.
func (m *Mover) IsStale(seq uint32) bool { return seq <= m.seen }

// Turns reports whether a direction intent along angleMdeg changes the
// motion (anything but repeating the current direction).
func (m *Mover) Turns(angleMdeg uint32) bool {
	return m.mode != walkDirection || m.facing != angleMdeg%MaxFacing
}

// FollowsPath reports whether a path intent ending at end continues the
// polyline in progress (the client re-sending it while walking, ISS-312)
// rather than starting a new one.
func (m *Mover) FollowsPath(end geom.Pt) bool {
	return m.mode == walkPath && len(m.path) > 0 && m.path[len(m.path)-1] == end
}

// Rebase stops the entity and puts it at p, where the client started its
// new motion (the guard's adoption, P1-A04); the intent applied next
// starts from there.
func (m *Mover) Rebase(p geom.Pt) {
	m.halt()
	m.pos = p
}

// FastForward runs the current motion for ms more at once (the time a
// rebased leg was rewound, P1-A04), without moving the step clock.
func (m *Mover) FastForward(ms num.Millis, speed int64, terr Terrain, lock Lock) {
	if ms <= 0 {
		return
	}
	at := m.lastAt
	m.lastAt = at - ms
	m.Step(at, speed, terr, lock)
}

// Clock is the server time the position was last stepped to.
func (m *Mover) Clock() num.Millis { return m.lastAt }

// Refuse handles a malformed intent (too many waypoints, DEC-2026-129②):
// nothing of it is applied, the entity stops, and code goes back to the
// sender. The sequence number is used up without advancing LastAccepted.
func (m *Mover) Refuse(seq uint32, code pb.ErrorCode) Result {
	if m.stale(seq) {
		return Result{Outcome: Stale, LastAccepted: m.accepted}
	}
	m.halt()
	r := m.result(Rejected, 0, 0)
	r.Code = code
	return r
}

// Direction handles a direction MoveIntent: walk on along angleMdeg until
// the next intent. It cancels a polyline in progress. Repeating the
// current direction keeps the current leg (no restart, no rounding).
func (m *Mover) Direction(seq, angleMdeg uint32, lock Lock) Result {
	if m.stale(seq) {
		return Result{Outcome: Stale, LastAccepted: m.accepted}
	}
	if lock != Free {
		m.halt()
		return m.result(Rejected, lockReason(lock), 0)
	}
	angleMdeg %= MaxFacing
	if m.mode == walkDirection && m.facing == angleMdeg {
		return m.result(Accepted, 0, 0)
	}
	m.halt()
	m.mode = walkDirection
	m.facing = angleMdeg
	m.startLeg(m.pos, unitVector(angleMdeg))
	return m.result(Accepted, 0, 0)
}

// Path handles a polyline MoveIntent. Segments are checked in order from
// the authoritative position; the first invalid one and everything after
// it are rejected, the valid prefix is walked (P1-A03 测试先行 4). An empty
// polyline stops the entity.
func (m *Mover) Path(seq uint32, waypoints []geom.Pt, terr Terrain, lock Lock) Result {
	if m.stale(seq) {
		return Result{Outcome: Stale, LastAccepted: m.accepted}
	}
	m.halt()
	if lock != Free {
		return m.result(Rejected, lockReason(lock), 0)
	}
	n, reason := validPrefix(m.pos, waypoints, terr)
	m.path = append(m.path, waypoints[:n]...)
	m.beginPath()
	switch {
	case n == len(waypoints):
		return m.result(Accepted, 0, 0)
	case n == 0:
		return m.result(Rejected, reason, 0)
	default:
		return m.result(Partial, reason, n)
	}
}

// validPrefix returns how many leading waypoints form valid segments from
// p, and the reason the next one is invalid.
func validPrefix(p geom.Pt, wps []geom.Pt, terr Terrain) (int, pb.CorrectionReason) {
	size := terr.Size()
	for i, w := range wps {
		if w.X < 0 || w.Y < 0 || w.X > size.X || w.Y > size.Y {
			return i, pb.CorrectionReason_CORRECTION_REASON_OUT_OF_BOUNDS
		}
		if !terr.Standable(w) || terr.SegmentBlocked(p, w) {
			return i, pb.CorrectionReason_CORRECTION_REASON_BLOCKED
		}
		p = w
	}
	return len(wps), 0
}

// beginPath starts the first non-empty leg of m.path, or stays idle.
func (m *Mover) beginPath() {
	m.pathNext = 0
	m.mode = walkPath
	if !m.nextLeg() {
		m.halt()
	}
}

// nextLeg starts the leg from the current position to the next waypoint
// that differs from it; false when the path is done.
func (m *Mover) nextLeg() bool {
	for m.pathNext < len(m.path) {
		w := m.path[m.pathNext]
		m.pathNext++
		if w != m.pos {
			m.startLeg(m.pos, geom.Sub(w, m.pos))
			m.facing = facingOf(m.legVec)
			return true
		}
	}
	return false
}

func (m *Mover) startLeg(from, vec geom.Pt) {
	m.legStart = from
	m.legVec = vec
	m.legLen = legDen(vec)
	m.legDist = 0
	m.legOff = geom.Pt{}
}

// at is the point dist along the current leg.
func (m *Mover) at(dist int64) geom.Pt {
	return geom.Pt{
		X: m.legStart.X + roundDiv(m.legVec.X*dist, m.legLen),
		Y: m.legStart.Y + roundDiv(m.legVec.Y*dist, m.legLen),
	}
}

// Step advances the motion to now at speed (mm/s, from
// attr.EffectiveMoveSpeed). Under a lock the motion stops (DEC-2026-120①;
// 04_ux/01 §6.1: hard control cancels a polyline). A direction walk that
// runs into a blocker slides along it (geom.Slide) and stops only where
// both axes are blocked. It returns
// true when the motion stopped during this step.
func (m *Mover) Step(now num.Millis, speed int64, terr Terrain, lock Lock) bool {
	dt := int64(now - m.lastAt)
	m.lastAt = now
	if m.mode == idle || dt <= 0 {
		return false
	}
	if lock != Free || speed <= 0 {
		if lock != Free {
			m.halt()
			return true
		}
		return false
	}
	adv := speed * dt // mm/s × ms = µm
	if m.mode == walkPath {
		return m.advancePath(adv)
	}
	return m.advanceDirection(adv, terr)
}

func (m *Mover) advancePath(adv int64) bool {
	d := m.legDist + adv
	for d >= m.legLen {
		d -= m.legLen
		m.pos = m.path[m.pathNext-1]
		if !m.nextLeg() {
			m.halt()
			return true
		}
	}
	m.legDist = d
	m.pos = m.at(d)
	return false
}

func (m *Mover) advanceDirection(adv int64, terr Terrain) bool {
	if adv == 0 {
		return false
	}
	d := m.legDist + adv
	w, ok := terr.(Walls)
	if !ok {
		// No edge geometry (test terrains): blockers stop, nothing slides.
		next := m.at(d)
		if stepBlocked(terr, m.pos, next) {
			m.halt()
			return true
		}
		m.legDist, m.pos = d, next
		return false
	}
	return m.slide(d, terr, w)
}

// slide walks a direction step to leg distance d by the wall-slide rule
// (geom.Slide: projection on the wall touched, the rest of the step used
// at once; 总指挥 2026-12-08 option B, the client predictor runs the same
// rule) in micrometres. A step that cannot move at all (head-on, an inner
// corner) ends the walk. The motion keeps its leg: legOff is how far the
// slides have put the entity off it, so the position is still recomputed
// from the leg start and nothing accumulates; with no slide yet the
// position is the leg's own (at). The whole-millimetre position is a
// standable rounding of the slide's end (settle); a step with none is
// refused and ends the walk where it was.
func (m *Mover) slide(d int64, terr Terrain, w Walls) bool {
	from := addPt(m.atUM(m.legDist), m.legOff)
	full := addPt(m.atUM(d), m.legOff)
	lo, hi := nearBox(from, full)
	m.walls = w.WallsNear(lo, hi, m.walls[:0])
	next := geom.Slide(from, full, terr.Size(), m.walls)
	if next == from {
		m.halt()
		return true
	}
	straight := next == full && m.legOff == (geom.Pt{})
	want := geom.ToMM(next, umPerMM)
	if straight {
		want = m.at(d)
	}
	pos, ok := settle(terr, next, want, m.pos)
	if !ok {
		m.halt()
		return true
	}
	m.legDist, m.pos = d, pos
	if !straight {
		m.legOff = geom.Sub(next, m.atUM(d))
	}
	return false
}

// settle picks the whole-millimetre position for a slide that ended at um
// (µm): want when standable, else the first standable of um's four
// floor/ceil roundings (x floor first, then y floor first). A walker
// inside a wall's skin (an adopted claim is whole millimetres, up to
// 0.71 mm nearer than the skin) slides at its own distance, and plain
// rounding could put it on or inside the blocker. With none standable the
// step is refused (false) — the last guard that no step ends inside a
// blocker — unless prev is not standable either: a walker already inside
// may still walk out.
func settle(terr Terrain, um, want, prev geom.Pt) (geom.Pt, bool) {
	if terr.Standable(want) {
		return want, true
	}
	x0, y0 := floorMM(um.X), floorMM(um.Y)
	for _, c := range [4]geom.Pt{{X: x0, Y: y0}, {X: x0, Y: y0 + 1}, {X: x0 + 1, Y: y0}, {X: x0 + 1, Y: y0 + 1}} {
		if terr.Standable(c) {
			return c, true
		}
	}
	return want, !terr.Standable(prev)
}

// nearBox is the box (mm) holding every edge whose slab a step from a
// toward b (µm) can touch, widened by the skin and rounding. A slide
// leaves the straight line a–b (it turns along each wall it touches) but
// never travels further than |b − a| in all, so the box is a's square of
// half side |Δx| + |Δy| ≥ |b − a|, not the box of a–b: with that, sliding
// south round w01's inner corner (18.9, 79.4) m missed the next edge down
// and walked into the cliff (diag-drift, build a08f5439).
func nearBox(a, b geom.Pt) (geom.Pt, geom.Pt) {
	const margin = geom.SlideSkin/geom.SlideUnit + 2
	reach := absI(b.X-a.X) + absI(b.Y-a.Y)
	lo := geom.Pt{X: floorMM(a.X-reach) - margin, Y: floorMM(a.Y-reach) - margin}
	hi := geom.Pt{X: floorMM(a.X+reach) + 1 + margin, Y: floorMM(a.Y+reach) + 1 + margin}
	return lo, hi
}

func absI(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func floorMM(um int64) int64 {
	q := um / umPerMM
	if um%umPerMM < 0 {
		q--
	}
	return q
}

// stepBlocked reports whether the step a→b (whole millimetres) leaves the
// map, ends where the entity cannot stand, or touches a blocker.
func stepBlocked(terr Terrain, a, b geom.Pt) bool {
	size := terr.Size()
	return b.X < 0 || b.Y < 0 || b.X > size.X || b.Y > size.Y ||
		!terr.Standable(b) || terr.SegmentBlocked(a, b)
}

// atUM is the point dist along the current leg in micrometres.
func (m *Mover) atUM(dist int64) geom.Pt {
	return geom.Pt{
		X: m.legStart.X*umPerMM + scaleUM(m.legVec.X, dist, m.legLen),
		Y: m.legStart.Y*umPerMM + scaleUM(m.legVec.Y, dist, m.legLen),
	}
}

// scaleUM is v × dist / den in micrometres (v × dist / den is in
// millimetres), rounded half away from zero without overflowing.
func scaleUM(v, dist, den int64) int64 {
	n := v * dist
	return n/den*umPerMM + roundDiv(n%den*umPerMM, den)
}

func addPt(a, b geom.Pt) geom.Pt { return geom.Pt{X: a.X + b.X, Y: a.Y + b.Y} }
