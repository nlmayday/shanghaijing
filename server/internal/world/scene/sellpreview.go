package scene

import (
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Sell preview (P2-B11 他方请求; ShopSellPreviewRequest 1004 →
// ShopSellPreview 1104). Selling and buying back belong to the BUYBACK
// service (24§4; the sell command's precheck maps ShopSell the same way,
// npc.need), so the request's NPC must have a BUYBACK service within its
// distance of the player. Anything else — npc_entity_id 0, not one of this
// map's NPCs, an NPC without a buyback service, too far — is
// WORLD_NPC_OUT_OF_RANGE. The service's state requirements do not refuse
// the preview (it changes nothing; the sale meets them).
//
// The preview reads the database, so the loop hands the request out
// (Config.PreviewSale) and the world calls the B line outside the loop;
// the answer comes back through SellPreviewed, which sends the preview
// with the request's request_id, or an ErrorReply with the failure's code:
// every request is answered.

// SellPreviewRequest is a sell preview request that passed the NPC check:
// the player, the envelope's request ID, the NPC entity and a copy of the
// ticked items.
type SellPreviewRequest struct {
	Character port.CharacterID
	RequestID string
	NPC       uint64
	Items     []*pb.ItemAmount
}

// sellPreviewCommand handles ShopSellPreviewRequest; it reports whether
// cmd was one.
func (s *Scene) sellPreviewCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetShopSellPreviewRequest()
	if in == nil {
		return false
	}
	switch {
	case !s.serviceInReach(e, in.GetNpcEntityId(), npc.Buyback):
		s.reply(t, cmd, e, codeOutOfRange)
	case s.cfg.PreviewSale == nil:
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
	default:
		items := make([]*pb.ItemAmount, len(in.GetItems()))
		for i, it := range in.GetItems() {
			items[i], _ = proto.Clone(it).(*pb.ItemAmount)
		}
		s.cfg.PreviewSale(SellPreviewRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId(),
			NPC: in.GetNpcEntityId(), Items: items})
	}
	return true
}

// serviceInReach reports whether NPC id has a service of type typ within
// its distance of e.
func (s *Scene) serviceInReach(e *entity.Entity, id uint64, typ npc.ServiceType) bool {
	st, isNPC := s.npcs[entity.ID(id)]
	n, there := s.ents.Get(entity.ID(id))
	if id == 0 || !isNPC || !there {
		return false
	}
	for _, sv := range st.Services {
		if sv.Type == typ && within(e.Move.Pos(), n.Move.Pos(), sv.Distance) {
			return true
		}
	}
	return false
}

// SellPreviewed answers preview request q on the loop: with a non-zero
// code (or a nil preview, UNAVAILABLE) an ErrorReply, else the B line's
// preview as it is. A player no longer on this map gets nothing.
func (s *Scene) SellPreviewed(t zone.Tick, q SellPreviewRequest, preview *pb.ShopSellPreview, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok {
		return
	}
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED && preview == nil {
		code = pb.ErrorCode_ERROR_CODE_UNAVAILABLE
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.replyID(t, e, q.RequestID, code)
		return
	}
	if s.cfg.Downlink != nil && e.Conn != "" {
		s.sendLogged(e.Character, e.Conn, q.RequestID, "sell preview not sent", &pb.Envelope{RequestId: q.RequestID,
			ServerTick: t.Seq, Payload: &pb.Envelope_ShopSellPreview{ShopSellPreview: preview}})
	}
}
