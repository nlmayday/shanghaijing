package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Waystone discovery (P2-A15; 02_requirements/24 §6.1, 09 §7: teleport
// to a camp opens after the first arrival on foot and the activation of
// its waystone). The loop detects a living player walking into a
// waystone's discover circle (after movement, like the region exits) and
// hands the activation to Config.Discover, which commits the B line's
// transaction outside the loop; the transaction is idempotent, so the
// loop asks once per waystone per stay on the map and walking in again
// asks nothing. Joining or being placed inside a circle (teleport, recall,
// respawn) is not arriving on foot: only a later walk-in counts.

// Waystone is one waystone of the map (world/landmarks row with
// is_waystone on the map's LANDMARK marker).
type Waystone struct {
	ID       string // landmark_id
	NameKey  string // display_name_key (EntityAppearance.landmark_name_key, P2-S07h)
	Center   geom.Pt
	RadiusMM int64 // discover_radius_m
	// Plain marks an ordinary landmark (is_waystone false, its marker
	// enabled; P2-S07e, ISS-333②): the walk-in records a discovery only,
	// no teleport activation.
	Plain bool
}

// DiscoverRequest is a player's first walk-in to a waystone, handed to
// Config.Discover on the loop.
type DiscoverRequest struct {
	Character port.CharacterID
	Waystone  string
	Map       string
	// Plain is Waystone.Plain of the landmark.
	Plain bool
	// Tick is the loop's tick (the activation's request ID is built from
	// it).
	Tick uint64
}

// waystoneAt is the waystone whose circle holds p (boundary included), ""
// outside every one, and whether it is a plain landmark.
func (s *Scene) waystoneAt(p geom.Pt) (string, bool) {
	for i := range s.cfg.Waystones {
		w := &s.cfg.Waystones[i]
		if geom.InCircle(w.Center, w.RadiusMM, p) {
			return w.ID, w.Plain
		}
	}
	return "", false
}

// waystones reports the waystones players walked into this tick.
func (s *Scene) waystones(t zone.Tick) {
	if len(s.cfg.Waystones) == 0 {
		return
	}
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player {
			continue
		}
		id, plain := s.waystoneAt(e.Move.Pos())
		if !e.LandmarkSeen {
			e.Landmark, e.LandmarkSeen = id, true
			continue
		}
		if id == e.Landmark {
			continue
		}
		e.Landmark = id
		if id != "" && e.Alive {
			s.discover(t, e, id, plain)
		}
	}
}

// discover asks for e's activation of waystone id once.
func (s *Scene) discover(t zone.Tick, e *entity.Entity, id string, plain bool) {
	if s.cfg.Discover == nil || e.Waystones[id] {
		return
	}
	if e.Waystones == nil {
		e.Waystones = map[string]bool{}
	}
	e.Waystones[id] = true
	s.cfg.Discover(DiscoverRequest{Character: e.Character, Waystone: id, Map: s.cfg.MapID, Plain: plain, Tick: t.Seq})
}

// WaystoneFailed forgets character c's request for waystone id after its
// transaction failed, so walking in again asks again.
func (s *Scene) WaystoneFailed(t zone.Tick, c port.CharacterID, id string) {
	s.begin(t)
	if e, ok := s.ents.ByCharacter(c); ok {
		delete(e.Waystones, id)
	}
}
