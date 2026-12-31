// Package sync turns one tick of a map's world state into downstream
// frames (P1-A07): the first frame a player gets is a full WorldSnapshot;
// after that, one WorldTickUpdate per tick with the view enters and
// leaves, the moves of entities that changed, the combat events and the
// player's own position correction, only when something changed. Frames
// go out through port.Downlink and never block the loop. Runs on the map
// loop only.
//
// World downlink rules agreed with the client (C line, P1-C05): self and
// entities share one server_tick base; moves never contain the observer
// itself (its position comes from snapshots, respawn results and
// corrections); WorldTickUpdate server_tick rises strictly per connection
// (one frame per tick); a stopping entity sends one last IDLE move; an
// entity jumping out of view (respawn) leaves through entities_left.
//
// Frames of one tick share their immutable sub-messages (one EntityMove
// and one EntityAppearance per entity per tick): receivers only encode
// them and must not modify them. The syncer itself encodes each shared
// sub-message once per tick and hands a tick update's downlink the
// encoded body with it (port.Outbound.Body, ISS-412, encode.go).
package sync

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Config wires a syncer.
type Config struct {
	MapID       string
	Instance    string
	ContentHash string
	TickHz      uint32
	// BudgetBytes caps one connection's WorldTickUpdate per tick; only
	// moves are cut to fit (nearest first). Required:
	// world_runtime.downlink_tick_budget_bytes.
	BudgetBytes int
	Downlink    port.Downlink
	// SafeZone reports a point inside one of the map's safe zones
	// (in_safe_zone of SelfState and EntityAppearance); nil: none.
	SafeZone func(geom.Pt) bool
	// GroundDrops lists the ground drops a player sees for its snapshot and
	// records them as shown (P2-A13); nil: none. PickupRangeMM is the
	// pickup range the snapshot carries (LOOT-GROUND-V1; 0: not sent).
	GroundDrops   func(*entity.Entity) []*pb.GroundDrop
	PickupRangeMM uint32
	// RegionBossWindows lists the map's region boss windows for a snapshot
	// (P2-A11, 09 §6 item 5); nil: none.
	RegionBossWindows func() []*pb.RegionBossWindow
	// Stance is how a viewer sees another entity (EntityAppearance.stance,
	// P2-C12: hit.Stance); nil: not sent.
	Stance func(viewer, other *entity.Entity) pb.GroundAreaStance
	// GroundAreas lists the ground areas a player sees for its snapshot and
	// records them as shown (P2-C12); nil: none.
	GroundAreas func(*entity.Entity) []*pb.GroundArea
	// MapView is a player's map view for its snapshot (P2-S07h); nil: not
	// sent.
	MapView func(*entity.Entity) *pb.MapView
}

// inSafeZone reports whether e stands in a safe zone.
func (s *Syncer) inSafeZone(e *entity.Entity) bool {
	return s.cfg.SafeZone != nil && s.cfg.SafeZone(e.Move.Pos())
}

// Views is the view state after the tick's sync-phase update (aoi.AOI).
type Views interface {
	Visible(aoi.ID) []aoi.ID
}

// Event is one combat or death event of the tick. Observers who see
// Subject (or saw it leave this tick) get it, and Subject itself if it is
// a player; Private events go to Subject only. Events are never cut.
type Event struct {
	Subject entity.ID
	Private bool
	// Others: the event goes to the observers only, not to Subject (the
	// subject gets its own copy, e.g. CastStarted with its cast_seq).
	Others bool
	// SeenOnly: only observers that still see the subject after this
	// tick's view update get it, not those that saw it leave (a respawn
	// out of view is a leave instead, C05 ④).
	SeenOnly bool
	Msg      *pb.WorldEvent
}

// Gone is an entity that left the map this tick and why (EntityLeft
// reason, P1-A15); entities gone without a record left out of range.
type Gone struct {
	ID     entity.ID
	Reason pb.LeaveReason
}

// Correction is a position correction for a player this tick.
type Correction struct {
	Entity entity.ID
	Msg    *pb.PositionCorrection
}

// Tick is the input of one flush.
type Tick struct {
	Seq      uint64
	At       num.Millis // server Unix ms of the tick
	Entities *entity.Table
	// Gone are the entities removed this tick with their leave reasons.
	Gone        []Gone
	Views       Views // nil: nobody sees anybody
	Changes     []aoi.Event
	Corrections []Correction
	Events      []Event
}

// moveKey is what a move broadcast says about an entity.
type moveKey struct {
	pos    geom.Pt
	facing uint32
	state  pb.MoveState
	speed  uint32
}

type lastState struct {
	key  moveKey
	seen uint64
}

// observer is what one player's connection has been sent.
type observer struct {
	snapped bool
	pending []entity.ID // moves cut by the budget, resent next tick (ID order)
	seen    uint64
}

// Syncer keeps what each entity last broadcast and what each connection
// has been sent.
type Syncer struct {
	cfg    Config
	last   map[entity.ID]lastState
	obs    map[entity.ID]*observer
	cur    []entState // this tick's entities, ID order
	evSize []int
	cands  []cand
	keys   []uint64 // cut: distance-ordered candidate keys
	// variants are this tick's redacted copies (ISS-366); refs is the
	// scratch list of a message's named IDs.
	variants []variant
	refs     []*uint64
	kept     []bool // cut: candidates sent this tick
	dropped  uint64
	// restance are the entities whose relations changed since the last
	// flush (RelationChanged).
	restance []entity.ID
	// reshow are the (viewer, entity) pairs to send again since the last
	// flush (Reshow).
	reshow []pair
	// enc encodes this tick's frames, each shared sub-message once (ISS-412).
	enc frameEnc
}

// pair is a viewer and an entity it sees.
type pair struct{ viewer, target entity.ID }

// New returns a syncer.
func New(cfg Config) (*Syncer, error) {
	if cfg.Downlink == nil {
		return nil, fmt.Errorf("sync: no downlink")
	}
	if cfg.BudgetBytes <= 0 {
		return nil, fmt.Errorf("sync: budget %d, want world_runtime.downlink_tick_budget_bytes", cfg.BudgetBytes)
	}
	return &Syncer{cfg: cfg, last: map[entity.ID]lastState{}, obs: map[entity.ID]*observer{}}, nil
}

// MarkSnapped records that player id has been given its snapshot outside
// the flush (the join reply, P1-A16), so the next flush sends updates only.
func (s *Syncer) MarkSnapped(id entity.ID) {
	o := s.obs[id]
	if o == nil {
		o = &observer{}
		s.obs[id] = o
	}
	o.snapped = true
	o.pending = o.pending[:0]
}

// Known reports whether entity id was in the latest flush, so a snapshot
// taken before the next flush can describe it.
func (s *Syncer) Known(id entity.ID) bool { return s.find(aoi.ID(id)) != nil }

// Dropped counts frames the downlink refused (unknown or closing conn).
func (s *Syncer) Dropped() uint64 { return s.dropped }

// Flush sends this tick's frames: a snapshot to players not yet given one,
// otherwise the tick update when anything changed for them.
func (s *Syncer) Flush(t Tick) {
	if t.Entities == nil {
		return
	}
	s.scan(t)
	s.resetVariants()
	s.enc.reset()
	s.sizeEvents(t.Events)
	ci := 0
	for _, e := range t.Entities.All() {
		lo := ci
		for lo < len(t.Changes) && t.Changes[lo].Observer < aoi.ID(e.ID) {
			lo++
		}
		hi := lo
		for hi < len(t.Changes) && t.Changes[hi].Observer == aoi.ID(e.ID) {
			hi++
		}
		ci = hi
		if e.Kind != entity.Player || e.Conn == "" {
			continue
		}
		s.flushPlayer(t, e, t.Changes[lo:hi])
	}
	s.sweep(t.Seq)
	s.restance = s.restance[:0]
	s.reshow = s.reshow[:0]
}

// RelationChanged records that the relations of ids changed (a party join
// or leave; later attack modes, red name, guild — P2-C12): on the next
// flush every observer seeing one of them gets its appearance again with
// the new stance, and each of them that observes gets every entity it sees
// again. Call it on the loop.
func (s *Syncer) RelationChanged(ids ...entity.ID) {
	s.restance = append(s.restance, ids...)
}

// Reshow records that what viewer sees of target changed for viewer alone
// (a waystone it activated, P2-S07h): on the next flush viewer gets
// target's appearance again if it still sees it. Call it on the loop.
func (s *Syncer) Reshow(viewer, target entity.ID) {
	s.reshow = append(s.reshow, pair{viewer: viewer, target: target})
}

func (s *Syncer) flushPlayer(t Tick, e *entity.Entity, chg []aoi.Event) {
	o := s.obs[e.ID]
	if o == nil {
		o = &observer{}
		s.obs[e.ID] = o
	}
	o.seen = t.Seq
	if !o.snapped {
		o.snapped = true
		o.pending = o.pending[:0]
		snap := s.Snapshot(t, e, pb.SnapshotReason_SNAPSHOT_REASON_ENTER)
		s.send(e.Conn, port.Outbound{Envelope: &pb.Envelope{ServerTick: t.Seq, Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: snap}}})
		return
	}
	if u := s.update(t, e, o, chg); u != nil {
		s.send(e.Conn, port.Outbound{Envelope: &pb.Envelope{ServerTick: t.Seq, Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: u}},
			Body: s.enc.tickBody(t.Seq, u)})
	}
}

func (s *Syncer) send(c port.ConnID, out port.Outbound) {
	if err := s.cfg.Downlink.Send(c, out); err != nil {
		s.dropped++
	}
}

// scan records every entity's move state and whether it changed since its
// last broadcast; a new entity counts as changed.
func (s *Syncer) scan(t Tick) {
	s.cur = s.cur[:0]
	for _, e := range t.Entities.All() {
		k := keyOf(e)
		l, ok := s.last[e.ID]
		s.last[e.ID] = lastState{key: k, seen: t.Seq}
		s.cur = append(s.cur, entState{e: e, key: k, changed: !ok || l.key != k, at: t.At})
	}
}

// sweep forgets entities and observers gone from the map.
func (s *Syncer) sweep(seq uint64) {
	for id, l := range s.last {
		if l.seen != seq {
			delete(s.last, id)
		}
	}
	for id, o := range s.obs {
		if o.seen != seq {
			delete(s.obs, id)
		}
	}
}

func keyOf(e *entity.Entity) moveKey {
	k := moveKey{pos: e.Move.Pos(), facing: e.Move.Facing(), state: pb.MoveState_MOVE_STATE_IDLE}
	if e.Move.Moving() {
		k.state = pb.MoveState_MOVE_STATE_WALKING
		k.speed = uint32(e.Speed())
	}
	return k
}
