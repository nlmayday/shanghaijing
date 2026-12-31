package sync

import (
	"slices"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// ISS-366 (ISS-365⑤, controller ruling 2026-12-28): an observer is never
// told the ID of an entity it cannot see. Every ID of another entity a
// broadcast names reads 0 to an observer outside that entity's view (a
// hit list drops it), the real ID to one inside it; the event's actor
// (its caster or source) always gets the real IDs. One rule for every
// entity the views filter, whatever the reason it is out of view.
//
// Allocation: the shared message goes out unchanged whenever the observer
// sees every entity it names, so the common case costs a few binary
// searches and no allocation. An observer missing some gets an immutable
// copy with those IDs cleared, built once per message and mask of unseen
// IDs per tick and shared by every observer with that mask (like the
// per-stance appearances). A copy is never reused across ticks or patched
// in place: the tick's encodings are cached by message (encode.go).

// viewer is what an observer sees this tick: its visible entities (ID
// order) and its view changes. on is false without views (no AOI: nothing
// is filtered).
type viewer struct {
	ent *entity.Entity
	vis []aoi.ID
	chg []aoi.Event
	on  bool
}

// variant is a redacted copy of a shared message for one mask of unseen
// IDs.
type variant struct {
	src  proto.Message
	mask uint64
	msg  proto.Message
	size int
}

// overflow is the mask bit of every ID past the 63rd; such masks are not
// cached.
const overflow = 63

// seen reports whether v may be told id: 0, itself, an entity it sees, or
// one that left its view this tick (it was just told).
func (v viewer) seen(id uint64) bool {
	if id == 0 || id == uint64(v.ent.ID) {
		return true
	}
	if _, ok := slices.BinarySearch(v.vis, aoi.ID(id)); ok {
		return true
	}
	for _, c := range v.chg {
		if !c.Enter && c.Target == aoi.ID(id) {
			return true
		}
	}
	return false
}

// resetVariants forgets the last tick's copies.
func (s *Syncer) resetVariants() {
	clear(s.variants)
	s.variants = s.variants[:0]
}

// mask is the set of m's named IDs v cannot see (bit i: the i-th, see
// refsOf), 0 when it sees them all or is the actor.
func (s *Syncer) mask(m proto.Message, v viewer) uint64 {
	if !v.on {
		return 0
	}
	actor, refs := refsOf(m, s.refs[:0])
	s.refs = refs
	if actor != 0 && actor == uint64(v.ent.ID) {
		return 0
	}
	var bits uint64
	for i, p := range refs {
		if !v.seen(*p) {
			bits |= 1 << min(i, overflow)
		}
	}
	clear(s.refs)
	return bits
}

// redacted is m as v may see it, with size its encoded size as an embedded
// field: m itself when v sees everything it names.
func (s *Syncer) redacted(m proto.Message, size int, v viewer) (proto.Message, int) {
	bits := s.mask(m, v)
	if bits == 0 {
		return m, size
	}
	cache := bits>>overflow == 0
	if cache {
		for i := range s.variants {
			if c := &s.variants[i]; c.src == m && c.mask == bits {
				return c.msg, c.size
			}
		}
	}
	out := proto.Clone(m)
	_, refs := refsOf(out, s.refs[:0])
	for _, p := range refs {
		if !v.seen(*p) {
			*p = 0
		}
	}
	clear(refs)
	s.refs = refs[:0]
	if sr := asSkillResolved(out); sr != nil { // a hit list drops what v cannot see
		sr.HitEntityIds = slices.DeleteFunc(sr.HitEntityIds, func(id uint64) bool { return id == 0 })
	}
	n := fieldSize(proto.Size(out))
	if cache {
		s.variants = append(s.variants, variant{src: m, mask: bits, msg: out, size: n})
	}
	return out, n
}

// eventFor is event i of the tick as v may see it, and its size.
func (s *Syncer) eventFor(i int, ev Event, v viewer) (*pb.WorldEvent, int) {
	m, n := s.redacted(ev.Msg, s.evSize[i], v)
	return m.(*pb.WorldEvent), n
}

// appearanceSeen is appearance a (size n) as v may see it.
func (s *Syncer) appearanceSeen(a *pb.EntityAppearance, n int, v viewer) (*pb.EntityAppearance, int) {
	m, sz := s.redacted(a, n, v)
	return m.(*pb.EntityAppearance), sz
}

// snapshotSeen clears in snap what v cannot see: the casters of the ground
// areas and the sources of v's own statuses (the visible entities go
// through appearanceFor). Lists shared with others are copied, not patched.
func (s *Syncer) snapshotSeen(snap *pb.WorldSnapshot, v viewer) {
	snap.GroundAreas = seenList(s, snap.GroundAreas, v)
	if snap.Self != nil {
		snap.Self.Effects = seenList(s, snap.Self.Effects, v)
	}
}

// seenList is list with each element as v may see it: list itself when
// nothing changes, otherwise a new slice.
func seenList[T proto.Message](s *Syncer, list []T, v viewer) []T {
	var out []T
	for i, m := range list {
		r, _ := s.redacted(m, 0, v)
		if out == nil && r == proto.Message(m) {
			continue
		}
		if out == nil {
			out = make([]T, i, len(list))
			copy(out, list[:i])
		}
		out = append(out, r.(T))
	}
	if out == nil {
		return list
	}
	return out
}
