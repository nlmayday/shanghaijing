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
// portal's blocked states, exitblocks.go); the handoff itself (waiting for the asset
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
	// Blocks are the portal's blocked_states, resolved against the
	// registry (ISS-273①).
	Blocks []ExitBlock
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
	// ID names the handoff on the source map (entity.HandoffID): every step
	// the world runs on the loop checks it is still this handoff. From is
	// where the player stood when it started (it cannot move meanwhile):
	// the landing of a rollback (ISS-273③).
	ID   uint64
	From geom.Pt
	// RequestID is the committed position's request ID when the scene knows
	// it (a teleport: its asset command's); the world builds a region exit's.
	// Undo: the position committed but the player cannot go (a teleport
	// whose player died before the commit came back, ISS-274⑤): the world
	// only rolls the position back and ends the handoff.
	RequestID string
	Undo      bool
	// Risk is a teleport's route risk_id (Exit.ID is its route): the
	// world's event when it rolls the trip back (ISS-280④).
	Risk string
}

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
	from := e.Move.Pos()
	id := s.beginHandoff(t, e)
	r := ExitRequest{Character: e.Character, Conn: e.Conn, Exit: *x, Tick: t.Seq, At: t.At, ID: id, From: from}
	s.awaitHandoff(int64(t.At), HandoffQuery{Character: e.Character, Exit: r})
	s.cfg.ExitTo(r)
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
