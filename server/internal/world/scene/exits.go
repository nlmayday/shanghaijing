package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Region exits (P2-A14; 03_content/10 §2.1): walking into an exit circle
// moves the player to the paired exit's landing point on the other map.
// The loop only detects the entry and runs the world precheck (the
// portal's blocked states); the handoff itself (waiting for the asset
// commands in flight, the position transaction, leaving and joining) runs
// outside the loop in package world, which ends it with EndHandoff when it
// fails. An exit fires once per entry: standing on in the circle does not
// fire again.

// Exit is one region exit of the map (world/portals row on the map's GATE
// marker).
type Exit struct {
	// ID is the portal_id.
	ID       string
	Center   geom.Pt
	RadiusMM int64
	// Destination and Arrival: the map and the landing point (the
	// destination's spawn point arrival_point_id).
	Destination port.MapID
	Arrival     geom.Pt
	// Blocked are the portal's blocked_states.
	Blocked []string
}

// ExitRequest is a player who walked into an exit and passed the
// precheck, handed to Config.ExitTo on the loop.
type ExitRequest struct {
	Character port.CharacterID
	Conn      port.ConnID
	Exit      Exit
	// Tick and At are the source loop's tick and its time (the position
	// transaction's request ID is built from the tick, the wait for asset
	// commands in flight counts from the time).
	Tick uint64
	At   num.Millis
	// Reason is the MapTransferNotice reason (zero: REGION_EXIT).
	// Committed: the position was already committed in the command's own
	// transaction (a teleport: fee and position in one, P2-A15), so the
	// handoff commits no position transaction of its own.
	Reason    pb.MapTransferReason
	Committed bool
}

// blockedInCombat is the blocked state the loop checks today; the others
// of world/portals.blocked_states (gray and red name, caves, extraction,
// pending loot, matches, escorts, trades, closing maps) belong to systems
// not built yet and are not checked.
const blockedInCombat = "IN_COMBAT"

// exitAt is the exit whose circle holds p (boundary included), nil
// outside every exit.
func (s *Scene) exitAt(p geom.Pt) *Exit {
	for i := range s.cfg.Exits {
		x := &s.cfg.Exits[i]
		if geom.InCircle(x.Center, x.RadiusMM, p) {
			return x
		}
	}
	return nil
}

// gateID is the ID of the exit holding p, "" outside.
func (s *Scene) gateID(p geom.Pt) string {
	if x := s.exitAt(p); x != nil {
		return x.ID
	}
	return ""
}

// exits fires the exits players walked into this tick (after movement).
func (s *Scene) exits(t zone.Tick) {
	if len(s.cfg.Exits) == 0 {
		return
	}
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player {
			continue
		}
		x := s.exitAt(e.Move.Pos())
		id := ""
		if x != nil {
			id = x.ID
		}
		if id == e.Gate {
			continue
		}
		e.Gate = id
		if x != nil && e.Alive && !e.Handoff {
			s.tryExit(t, e, x)
		}
	}
}

// tryExit refuses an exit blocked by e's state (the player is told) or
// hands it to Config.ExitTo and marks the handoff under way.
func (s *Scene) tryExit(t zone.Tick, e *entity.Entity, x *Exit) {
	if code := s.exitBlocked(e, x); code != 0 {
		s.replyID(t, e, "", code)
		return
	}
	if s.cfg.ExitTo == nil {
		return
	}
	e.Handoff = true
	s.cfg.ExitTo(ExitRequest{Character: e.Character, Conn: e.Conn, Exit: *x, Tick: t.Seq, At: t.At})
}

func (s *Scene) exitBlocked(e *entity.Entity, x *Exit) pb.ErrorCode {
	for _, b := range x.Blocked {
		if b == blockedInCombat && s.InCombat(e) {
			return pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT
		}
	}
	return 0
}

// EndHandoff ends character c's handoff that failed: it stays, and with a
// non-zero code the player is told why.
func (s *Scene) EndHandoff(t zone.Tick, c port.CharacterID, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok {
		return
	}
	e.Handoff = false
	if code != 0 {
		s.replyID(t, e, "", code)
	}
}

// PendingAssets is the number of character c's asset commands in flight
// on this loop (the handoff waits for them, 05_technology/02 §1.1 failure
// 4).
func (s *Scene) PendingAssets(c port.CharacterID) int {
	if s.cfg.Assets == nil {
		return 0
	}
	return s.cfg.Assets.PendingCount(c)
}
