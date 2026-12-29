package timeline

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Positions, terrain and the field of a scenario with Space (P1-A21). All
// geometry is integer millimetres; nothing accumulates in floating point.
// Walking treats obstacles inflated by the body radius and the bounds
// deflated by it (a centre may touch, never enter); line of sight and
// projectiles test the obstacles themselves. Boundaries never block: a
// segment is blocked only through a box's open interior.

// cornerClearance keeps a route's corner waypoints this far outside an
// inflated obstacle, so integer truncation along a leg never steps inside
// (engineering constant, not a gameplay number).
const cornerClearance = 10

// body is a unit's position and movement state (Space only).
type body struct {
	pos    geom.Pt
	facing uint32
	intent MoveIntent
	walked MoveKind // what the last movement event said ("" before any)
	acc    int64    // sub-millimetre walking remainder, mm·ms
}

// spaceState is the run's terrain.
type spaceState struct {
	s        Space
	walls    []Box     // obstacles inflated by the body radius
	field    Box       // bounds deflated by the body radius
	bounded  bool      // the field has bounds
	corners  []geom.Pt // route waypoints around the walls, standable ones only
	radius   int64
	viewBuf  []UnitView
	routeBuf []geom.Pt
	next     []geom.Pt                    // walk's new positions
	ready    map[build.SkillID]num.Millis // View.Ready, reused
}

func (b Box) valid() bool { return b.Min.X <= b.Max.X && b.Min.Y <= b.Max.Y }

func (b Box) grow(r int64) Box {
	return Box{Min: geom.Pt{X: b.Min.X - r, Y: b.Min.Y - r}, Max: geom.Pt{X: b.Max.X + r, Y: b.Max.Y + r}}
}

// inside reports p in the open interior of b.
func (b Box) inside(p geom.Pt) bool {
	return b.Min.X < p.X && p.X < b.Max.X && b.Min.Y < p.Y && p.Y < b.Max.Y
}

// holds reports p in the closed box b.
func (b Box) holds(p geom.Pt) bool {
	return b.Min.X <= p.X && p.X <= b.Max.X && b.Min.Y <= p.Y && p.Y <= b.Max.Y
}

// newSpace validates the scenario's Space and prepares its terrain.
func newSpace(s *Space) (*spaceState, error) {
	if s.Start < 0 || s.BodyRadius < 0 || s.Objective.Radius < 0 {
		return nil, fmt.Errorf("%w: space start, body radius and objective radius must be non-negative", ErrInvalid)
	}
	st := &spaceState{s: *s, radius: int64(s.BodyRadius)}
	if s.Bounds != (Box{}) {
		st.field, st.bounded = s.Bounds.grow(-st.radius), true
		if !s.Bounds.valid() || !st.field.valid() {
			return nil, fmt.Errorf("%w: space bounds %+v smaller than a body", ErrInvalid, s.Bounds)
		}
	}
	for _, o := range s.Obstacles {
		if !o.valid() {
			return nil, fmt.Errorf("%w: obstacle %+v", ErrInvalid, o)
		}
		st.walls = append(st.walls, o.grow(st.radius))
	}
	for _, w := range st.walls {
		c := w.grow(cornerClearance)
		for _, p := range []geom.Pt{c.Min, {X: c.Max.X, Y: c.Min.Y}, c.Max, {X: c.Min.X, Y: c.Max.Y}} {
			if st.Standable(p) {
				st.corners = append(st.corners, p)
			}
		}
	}
	return st, nil
}

// Standable reports whether a body may stand with its centre at p
// (combat.Ground).
func (s *spaceState) Standable(p geom.Pt) bool {
	if s.bounded && !s.field.holds(p) {
		return false
	}
	for _, w := range s.walls {
		if w.inside(p) {
			return false
		}
	}
	return true
}

// SegmentBlocked reports whether walking or displacing a→b crosses a wall
// or leaves the field (combat.Ground; the field is convex, so only b can
// leave it).
func (s *spaceState) SegmentBlocked(a, b geom.Pt) bool {
	if s.bounded && !s.field.holds(b) {
		return true
	}
	for _, w := range s.walls {
		if crosses(a, b, w) {
			return true
		}
	}
	return false
}

// sightBlocked reports whether an obstacle hides b from a (line of sight,
// projectiles).
func (s *spaceState) sightBlocked(a, b geom.Pt) bool {
	for _, o := range s.s.Obstacles {
		if crosses(a, b, o) {
			return true
		}
	}
	return false
}

var _ combat.Ground = (*spaceState)(nil)

// frac is the rational n/d with d > 0.
type frac struct{ n, d int64 }

func less(a, b frac) bool { return a.n*b.d < b.n*a.d }

// crosses reports whether segment az passes through the open interior of
// b: some t in [0, 1] with a + t·(z − a) strictly inside on both axes
// (exact integer slabs). With lo the largest and hi the smallest open
// slab bound, that is lo < hi, lo < 1 and hi > 0.
func crosses(a, z geom.Pt, b Box) bool {
	lo, hi := frac{-1, 1}, frac{2, 1} // unconstrained: wider than [0, 1]
	for _, ax := range [2][4]int64{{a.X, z.X - a.X, b.Min.X, b.Max.X}, {a.Y, z.Y - a.Y, b.Min.Y, b.Max.Y}} {
		p0, d, mn, mx := ax[0], ax[1], ax[2], ax[3]
		if d == 0 {
			if p0 <= mn || p0 >= mx {
				return false
			}
			continue
		}
		from, to := frac{mn - p0, d}, frac{mx - p0, d}
		if d < 0 {
			from, to = frac{p0 - mx, -d}, frac{p0 - mn, -d}
		}
		if less(lo, from) {
			lo = from
		}
		if less(to, hi) {
			hi = to
		}
	}
	return less(lo, hi) && less(lo, frac{1, 1}) && less(frac{0, 1}, hi)
}

// route is the waypoints from from to goal: goal alone when the straight
// line is clear, else the shortest way over the walls' corners (exact
// integer lengths, ties to the earlier corner); nil without a way.
func (s *spaceState) route(from, goal geom.Pt) []geom.Pt {
	out := s.routeBuf[:0]
	if !s.SegmentBlocked(from, goal) {
		s.routeBuf = append(out, goal)
		return s.routeBuf
	}
	n := len(s.corners)
	nodes := append(append(make([]geom.Pt, 0, n+1), s.corners...), goal)
	dist, prev, done := make([]int64, n+1), make([]int, n+1), make([]bool, n+1)
	for i, p := range nodes {
		dist[i], prev[i] = -1, -1
		if !s.SegmentBlocked(from, p) {
			dist[i] = combat.Isqrt(geom.Dist2(from, p))
		}
	}
	for {
		k := -1
		for i := range nodes {
			if !done[i] && dist[i] >= 0 && (k < 0 || dist[i] < dist[k]) {
				k = i
			}
		}
		if k < 0 || k == n {
			break
		}
		done[k] = true
		for i, p := range nodes {
			if done[i] || s.SegmentBlocked(nodes[k], p) {
				continue
			}
			if nd := dist[k] + combat.Isqrt(geom.Dist2(nodes[k], p)); dist[i] < 0 || nd < dist[i] {
				dist[i], prev[i] = nd, k
			}
		}
	}
	if dist[n] < 0 {
		return nil
	}
	for i := n; i >= 0; i = prev[i] {
		out = append(out, nodes[i])
	}
	slices.Reverse(out)
	s.routeBuf = out
	return out
}

// place puts the units on the opening lines: side 0 on x = −Start/2 facing
// +x, the other sides on x = Start − Start/2 facing −x, each side's units
// in ID order two body radii apart along y, centred on y = 0; a combatant's
// own Pos wins. Every position must be standable.
func (s *spaceState) place(units []*unit) error {
	count, seen := map[bool]int64{}, map[bool]int64{}
	for _, u := range units {
		count[u.c.Side == 0]++
	}
	left, right := -int64(s.s.Start)/2, int64(s.s.Start)-int64(s.s.Start)/2
	for _, u := range units {
		l := u.c.Side == 0
		k, n := seen[l], count[l]
		seen[l]++
		u.pos, u.facing = geom.Pt{X: right, Y: (2*k - (n - 1)) * s.radius}, 180_000
		if l {
			u.pos, u.facing = geom.Pt{X: left, Y: (2*k - (n - 1)) * s.radius}, 0
		}
		if u.c.Pos != nil {
			u.pos, u.facing = *u.c.Pos, u.c.Facing
		}
		if !s.Standable(u.pos) {
			return fmt.Errorf("%w: combatant %s at %v cannot stand there", ErrInvalid, u.c.ID, u.pos)
		}
	}
	return nil
}
