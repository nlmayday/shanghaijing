package sync

import (
	"slices"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// truncatedSize is moves_truncated = true on the wire (tag 6, one byte).
const truncatedSize = 2

// cand is a move that may go into an observer's frame.
type cand struct {
	d2 int64 // squared distance to the observer, mm²
	st *entState
}

func (s *Syncer) sizeEvents(evs []Event) {
	s.evSize = s.evSize[:0]
	for _, ev := range evs {
		s.evSize = append(s.evSize, fieldSize(proto.Size(ev.Msg)))
	}
}

// update builds player e's frame for the tick, nil when nothing changed
// for it. Entered, left, events and the correction always go in; moves
// fill what the budget leaves, nearest first, and the rest wait in
// o.pending for the next tick.
func (s *Syncer) update(t Tick, e *entity.Entity, o *observer, chg []aoi.Event) *pb.WorldTickUpdate {
	var vis []aoi.ID
	if t.Views != nil {
		vis = t.Views.Visible(aoi.ID(e.ID))
	}
	u := &pb.WorldTickUpdate{}
	v := viewer{ent: e, vis: vis, chg: chg, on: t.Views != nil}
	fixed := s.viewChanges(u, v, t.Gone)
	fixed += s.restanced(u, v)
	fixed += s.reshown(u, v)
	for i, ev := range t.Events {
		if audience(ev, e.ID, vis, chg) {
			m, sz := s.eventFor(i, ev, v) // ISS-366: unseen entities read 0
			u.Events = append(u.Events, m)
			fixed += sz
		}
	}
	for _, c := range t.Corrections {
		if c.Entity == e.ID {
			u.Correction = c.Msg
		}
	}
	if u.Correction != nil {
		fixed += fieldSize(proto.Size(u.Correction))
	}
	// Every frame carries the server time (P1-S07): tag 7 and the varint.
	fixed += 1 + protowire.SizeVarint(uint64(t.At))
	s.moves(u, e, o, vis, chg, s.cfg.BudgetBytes-fixed)
	if len(u.Entered) == 0 && len(u.Left) == 0 && len(u.Events) == 0 && len(u.Moves) == 0 && u.Correction == nil {
		return nil
	}
	u.ServerTimeUnixMs = int64(t.At)
	return u
}

// viewChanges fills entered and left and returns their encoded size.
func (s *Syncer) viewChanges(u *pb.WorldTickUpdate, v viewer, gone []Gone) int {
	size := 0
	for _, c := range v.chg {
		if !c.Enter {
			l := &pb.EntityLeft{EntityId: uint64(c.Target), Reason: leaveReason(entity.ID(c.Target), gone)}
			u.Left = append(u.Left, l)
			size += fieldSize(proto.Size(l))
			continue
		}
		if st := s.find(c.Target); st != nil {
			a, sz := st.appearanceFor(s, v)
			u.Entered = append(u.Entered, a)
			size += sz
		}
	}
	return size
}

// restanced re-enters, for observer e, the visible entities whose relation
// to e changed this tick (RelationChanged named them or e itself) with
// their new stance, except those entering anyway; returns their size.
func (s *Syncer) restanced(u *pb.WorldTickUpdate, v viewer) int {
	if len(s.restance) == 0 {
		return 0
	}
	all := slices.Contains(s.restance, v.ent.ID)
	size := 0
	for _, id := range v.vis {
		if (!all && !slices.Contains(s.restance, entity.ID(id))) || entering(v.chg, id) {
			continue
		}
		if st := s.find(id); st != nil {
			a, sz := st.appearanceFor(s, v)
			u.Entered = append(u.Entered, a)
			size += sz
		}
	}
	return size
}

// reshown re-enters, for observer e, the visible entities Reshow named for
// it, except those entering or re-entered anyway; returns their size.
func (s *Syncer) reshown(u *pb.WorldTickUpdate, v viewer) int {
	size := 0
	for _, p := range s.reshow {
		if p.viewer != v.ent.ID || entering(v.chg, aoi.ID(p.target)) || inEntered(u, p.target) {
			continue
		}
		if _, ok := slices.BinarySearch(v.vis, aoi.ID(p.target)); !ok {
			continue
		}
		if st := s.find(aoi.ID(p.target)); st != nil {
			a, sz := st.appearanceFor(s, v)
			u.Entered = append(u.Entered, a)
			size += sz
		}
	}
	return size
}

// inEntered reports whether u already enters id.
func inEntered(u *pb.WorldTickUpdate, id entity.ID) bool {
	for _, a := range u.Entered {
		if a.GetRef().GetEntityId() == uint64(id) {
			return true
		}
	}
	return false
}

// leaveReason is why id left a view: its record among the entities gone
// this tick, out of range otherwise.
func leaveReason(id entity.ID, gone []Gone) pb.LeaveReason {
	for _, g := range gone {
		if g.ID == id {
			return g.Reason
		}
	}
	return pb.LeaveReason_LEAVE_REASON_OUT_OF_RANGE
}

// audience reports whether observer obs gets event ev: the subject itself,
// and for public events whoever sees the subject or saw it leave now.
func audience(ev Event, obs entity.ID, vis []aoi.ID, chg []aoi.Event) bool {
	if ev.Subject == obs {
		return !ev.Others
	}
	if ev.Private {
		return false
	}
	if _, ok := slices.BinarySearch(vis, aoi.ID(ev.Subject)); ok {
		return true
	}
	if ev.SeenOnly {
		return false
	}
	for _, c := range chg {
		if !c.Enter && c.Target == aoi.ID(ev.Subject) {
			return true
		}
	}
	return false
}

// moves adds the visible entities that changed this tick or were cut
// before, except those entering now (their appearance has the move).
func (s *Syncer) moves(u *pb.WorldTickUpdate, e *entity.Entity, o *observer, vis []aoi.ID, chg []aoi.Event, room int) {
	s.cands = s.cands[:0]
	total, pi, ci := 0, 0, 0
	at := e.Move.Pos()
	// vis, o.pending and s.cur are all in ID order: one merge walk.
	for _, id := range vis {
		for pi < len(o.pending) && o.pending[pi] < entity.ID(id) {
			pi++
		}
		cut := pi < len(o.pending) && o.pending[pi] == entity.ID(id)
		for ci < len(s.cur) && s.cur[ci].e.ID < entity.ID(id) {
			ci++
		}
		if ci == len(s.cur) || s.cur[ci].e.ID != entity.ID(id) {
			continue // gone this tick
		}
		st := &s.cur[ci]
		if (!st.changed && !cut) || entering(chg, id) {
			continue
		}
		st.moveMsg()
		dx, dy := st.key.pos.X-at.X, st.key.pos.Y-at.Y
		s.cands = append(s.cands, cand{d2: dx*dx + dy*dy, st: st})
		total += st.moveSz
	}
	o.pending = o.pending[:0]
	s.enc.moves = s.enc.moves[:0]
	if len(s.cands) == 0 {
		return
	}
	u.Moves = make([]*pb.EntityMove, 0, len(s.cands))
	if total <= room {
		for _, c := range s.cands {
			u.Moves = append(u.Moves, c.st.move)
			s.enc.moves = append(s.enc.moves, c.st)
		}
		return
	}
	s.cut(u, o, room-truncatedSize)
}

// cut keeps the nearest moves that fit in room and queues the rest.
func (s *Syncer) cut(u *pb.WorldTickUpdate, o *observer, room int) {
	u.MovesTruncated = true
	// Sort keys: squared distance (saturated at 2^32-1 mm², about 65 m,
	// beyond any view radius) above the candidate's index, so equal
	// distances keep ID order. A plain uint64 sort is several times faster
	// than a comparison function.
	s.keys = s.keys[:0]
	for i, c := range s.cands {
		d := uint64(min(c.d2, maxD2))
		s.keys = append(s.keys, d<<32|uint64(i))
	}
	slices.Sort(s.keys)
	if cap(s.kept) < len(s.cands) {
		s.kept = make([]bool, len(s.cands))
	}
	s.kept = s.kept[:len(s.cands)]
	clear(s.kept)
	used := 0
	for _, k := range s.keys {
		c := s.cands[uint32(k)]
		if used+c.st.moveSz > room {
			break
		}
		used += c.st.moveSz
		s.kept[uint32(k)] = true
		u.Moves = append(u.Moves, c.st.move)
		s.enc.moves = append(s.enc.moves, c.st)
	}
	for i, c := range s.cands {
		if !s.kept[i] {
			o.pending = append(o.pending, c.st.e.ID)
		}
	}
}

// maxD2 is the largest squared distance the cut tells apart.
const maxD2 = 1<<32 - 1

func entering(chg []aoi.Event, id aoi.ID) bool {
	for _, c := range chg {
		if c.Enter && c.Target == id {
			return true
		}
	}
	return false
}
