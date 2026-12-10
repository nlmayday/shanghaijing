package scene

import (
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Teleport destination list (P2-A15; P2-B12 他方请求②; 24 §6.2; ISS-281).
// A TeleportDestinationsRequest names the transport entity the player
// stands at: a camp courier NPC or a waystone entity, both modelled as an
// NPC whose TRANSPORT service carries route_ids. There is no remote entry
// from the world map: npc_entity_id 0, an entity that is not one of this
// map's NPCs, an NPC without a TRANSPORT service, or every TRANSPORT
// service out of its distance is WORLD_NPC_OUT_OF_RANGE. The service's
// state requirements do not refuse the list: combat is shown on the
// entries instead (and the teleport itself is refused, teleportState).
//
// The list reads the database, so the loop hands the request out
// (Config.ListTeleports) and the world calls the B line outside the loop;
// the answer comes back through TeleportListed, which overlays the world
// state reasons on the discovered entries in the proto's order (IN_COMBAT
// is the only one this phase can judge; RED_NAME, GRAY_NAME, CAVE,
// EXTRACTING and CARRYING_SETTLEMENT_LOOT come with their systems) and
// sends the TeleportDestinationsView with the request's request_id.
// Undiscovered entries stay NOT_DISCOVERED; whether to show them is the
// client's choice (ISS-281).

// TeleportListRequest is a destination list request that passed the NPC
// check: the player, the envelope's request ID, the NPC entity and the
// TRANSPORT service whose routes to list.
type TeleportListRequest struct {
	Character port.CharacterID
	RequestID string
	NPC       uint64
	ServiceID string
}

// teleportListCommand handles TeleportDestinationsRequest; it reports
// whether cmd was one.
func (s *Scene) teleportListCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetTeleportDestinationsRequest()
	if in == nil {
		return false
	}
	svc, code := s.transportService(e, in.GetNpcEntityId())
	switch {
	case code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
		s.reply(t, cmd, e, code)
	case s.cfg.ListTeleports == nil:
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
	default:
		s.cfg.ListTeleports(TeleportListRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId(),
			NPC: in.GetNpcEntityId(), ServiceID: svc})
	}
	return true
}

// transportService is the first TRANSPORT service of NPC id within its
// distance of e; anything else is WORLD_NPC_OUT_OF_RANGE.
func (s *Scene) transportService(e *entity.Entity, id uint64) (string, pb.ErrorCode) {
	st, isNPC := s.npcs[entity.ID(id)]
	n, there := s.ents.Get(entity.ID(id))
	if id == 0 || !isNPC || !there {
		return "", codeOutOfRange
	}
	for _, sv := range st.Services {
		if sv.Type == npc.Transport && within(e.Move.Pos(), n.Move.Pos(), sv.Distance) {
			return sv.ID, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
		}
	}
	return "", codeOutOfRange
}

// TeleportListed answers list request q on the loop: with a non-zero code
// an ErrorReply, else view with the world state reasons overlaid on its
// discovered entries (copies; the B line's list is left as it is). A
// player no longer on this map gets nothing.
func (s *Scene) TeleportListed(t zone.Tick, q TeleportListRequest, view *pb.TeleportDestinationsView, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok {
		return
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.replyID(t, e, q.RequestID, code)
		return
	}
	out := &pb.TeleportDestinationsView{NpcEntityId: q.NPC, ConfigHash: view.GetConfigHash(),
		Destinations: s.overlayBlocks(e, view.GetDestinations())}
	if s.cfg.Downlink != nil && e.Conn != "" {
		_ = s.cfg.Downlink.Send(e.Conn, port.Outbound{Envelope: &pb.Envelope{RequestId: q.RequestID, ServerTick: t.Seq,
			Payload: &pb.Envelope_TeleportDestinationsView{TeleportDestinationsView: out}}})
	}
}

// overlayBlocks is list with e's world state block reason on every
// discovered entry the B line left NONE.
func (s *Scene) overlayBlocks(e *entity.Entity, list []*pb.TeleportDestination) []*pb.TeleportDestination {
	reason := s.teleportBlock(e)
	out := make([]*pb.TeleportDestination, 0, len(list))
	for _, d := range list {
		if reason == pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE || !d.GetDiscovered() ||
			d.GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE {
			out = append(out, d)
			continue
		}
		c, _ := proto.Clone(d).(*pb.TeleportDestination)
		c.BlockReason = reason
		out = append(out, c)
	}
	return out
}

// teleportBlock is the first world state reason of 24 §6.2 that holds for
// e, in the proto's order; NONE when none does.
func (s *Scene) teleportBlock(e *entity.Entity) pb.TeleportBlockReason {
	if s.InCombat(e) {
		return pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_IN_COMBAT
	}
	return pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE
}
