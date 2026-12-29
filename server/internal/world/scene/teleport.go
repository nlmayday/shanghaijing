package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Teleport (P2-A15; 02_requirements/24 §6). A Teleport is an asset
// command: the B line commits the fee and the new position in one
// transaction (P2-B12, FR-TELE-001). Before anything is charged the loop
// refuses it dead, in combat, channeling or handing off, then checks the
// transport NPC (P2-A17) and that the route lands somewhere this process
// runs. Only a committed teleport moves the player: on this map the
// server places it at the route's spawn point; to another map it hands
// off like a region exit, without a position transaction of its own (the
// teleport's committed it). A failed transaction leaves it where it is.
//
// A player who died between the commit and its answer is not moved; the
// world rolls the committed position back (ExitRequest.Undo, ISS-274⑤ by
// the ISS-273③ ruling). Refunding the fee is not part of it.

// Destination is where a teleport route leaving this map lands
// (npc/transport row: destination map, spawn point spawn_id).
type Destination struct {
	Route   string
	Map     port.MapID
	Arrival geom.Pt
	// Here: the destination is this map. Runs: the destination map runs in
	// this process (else the teleport is refused before the fee).
	Here bool
	Runs bool
	// Closed: the route is not open (npc/transport.open false, DEC-173):
	// refused with TELEPORT_NOT_OPEN before the fee.
	Closed bool
	// Risk is the route's risk_id (the event of a rolled back trip).
	Risk string
}

// teleportState is the world state precheck of a teleport (P2-S04 table:
// combat, channel, death; a handoff under way is a map transfer).
func (s *Scene) teleportState(e *entity.Entity) pb.ErrorCode {
	switch {
	case !e.Alive:
		return pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	case s.InCombat(e):
		return pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT
	case e.Channel.Active():
		return pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING
	case e.Handoff:
		return pb.ErrorCode_ERROR_CODE_WORLD_BUSY
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// teleportRoute checks that the route exists from this map and that its
// destination runs here.
func (s *Scene) teleportRoute(ac *pb.AssetCommand) pb.ErrorCode {
	d, ok := s.cfg.Teleports[ac.GetTeleport().GetDestinationId()]
	switch {
	case !ok:
		return pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	case d.Closed:
		return pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_OPEN
	case !d.Runs:
		return pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// committed runs on the loop once the kernel committed a command this
// loop submitted (the gate's committed hook): a teleport lands.
func (s *Scene) committed(c port.CharacterID, ac *pb.AssetCommand, res *pb.AssetCommandResult) {
	s.tutorialCommitted(c, ac)
	s.rewardCultivationCommitted(c, res)
	if s.gearCommitted(c, ac) || s.growthCommitted(c, ac) || s.questCommitted(c, ac) || s.loadoutCommitted(c, ac) ||
		ac.GetOperation() != pb.AssetOperation_ASSET_OPERATION_TELEPORT {
		return
	}
	d, ok := s.cfg.Teleports[ac.GetTeleport().GetDestinationId()]
	e, inMap := s.ents.ByCharacter(c)
	if !ok || !inMap {
		return
	}
	t := s.now()
	if d.Here && e.Alive {
		_ = s.Teleport(t, e, d.Arrival)
		return
	}
	if s.cfg.ExitTo == nil {
		return
	}
	from := e.Move.Pos()
	r := ExitRequest{Character: e.Character, Conn: e.Conn, Exit: Exit{ID: d.Route, Destination: d.Map, Arrival: d.Arrival},
		Tick: t.Seq, At: t.At, Reason: pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT, Committed: true,
		ID: s.beginHandoff(t, e), From: from, RequestID: ac.GetRequestId(), Undo: !e.Alive, Risk: d.Risk}
	s.awaitHandoff(int64(t.At), HandoffQuery{Character: e.Character, Exit: r})
	s.cfg.ExitTo(r)
}
