package scene

import (
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Shop view (P2-B10 他方请求②; ShopViewRequest 1003 → ShopView 1103;
// UI-SHOP-001). The request names the shop and the NPC the player stands
// at: the shop must be one of that NPC's own SHOP services, within its
// distance. Anything else — npc_entity_id 0, not one of this map's NPCs,
// a shop of another NPC, an empty shop_id, too far — is
// WORLD_NPC_OUT_OF_RANGE: no shop is browsed remotely. The service's state
// requirements do not refuse the view (it changes nothing; a purchase meets
// them, commandService).
//
// The view reads the database, so the loop hands the request out
// (Config.ViewShop) and the world calls the B line outside the loop; the
// answer comes back through ShopViewed, which sends the view with the
// request's request_id and npc_entity_id, or an ErrorReply with the
// failure's code: every request is answered.
//
// The world overlay of access and sin_value: the B line gives OK and 0.
// Red and gray names (SHOP_ACCESS_RED_NAME_DENIED, GRAY_NAME_LIMITED with
// sin_value) come with the PK sin system, which the world does not have
// yet; an NPC's own state (SHOP_ACCESS_NPC_UNAVAILABLE) comes with NPCs
// that can stop serving — this phase's NPCs always serve. Until then the
// B line's values pass through unchanged.

// ShopViewRequest is a shop view request that passed the NPC check: the
// player, the envelope's request ID, the NPC entity and the shop (its SHOP
// service ID).
type ShopViewRequest struct {
	Character port.CharacterID
	RequestID string
	NPC       uint64
	ShopID    string
}

// shopViewCommand handles ShopViewRequest; it reports whether cmd was one.
func (s *Scene) shopViewCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetShopViewRequest()
	if in == nil {
		return false
	}
	switch {
	case !s.ownShopInReach(e, in.GetNpcEntityId(), in.GetShopId()):
		s.reply(t, cmd, e, codeOutOfRange)
	case s.cfg.ViewShop == nil:
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
	default:
		s.cfg.ViewShop(ShopViewRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId(),
			NPC: in.GetNpcEntityId(), ShopID: in.GetShopId()})
	}
	return true
}

// ownShopInReach reports whether shop is a SHOP service of NPC id within
// its distance of e.
func (s *Scene) ownShopInReach(e *entity.Entity, id uint64, shop string) bool {
	st, isNPC := s.npcs[entity.ID(id)]
	n, there := s.ents.Get(entity.ID(id))
	if id == 0 || shop == "" || !isNPC || !there {
		return false
	}
	for _, sv := range st.Services {
		if sv.Type == npc.Shop && sv.ID == shop && within(e.Move.Pos(), n.Move.Pos(), sv.Distance) {
			return true
		}
	}
	return false
}

// ShopViewed answers view request q on the loop: with a non-zero code an
// ErrorReply, else a copy of view carrying the NPC entity (the B line's
// view is left as it is). A player no longer on this map gets nothing.
func (s *Scene) ShopViewed(t zone.Tick, q ShopViewRequest, view *pb.ShopView, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok {
		return
	}
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED && view == nil {
		code = pb.ErrorCode_ERROR_CODE_UNAVAILABLE
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.replyID(t, e, q.RequestID, code)
		return
	}
	out, _ := proto.Clone(view).(*pb.ShopView)
	out.NpcEntityId = q.NPC
	if s.cfg.Downlink != nil && e.Conn != "" {
		s.sendLogged(e.Character, e.Conn, q.RequestID, "shop view not sent", &pb.Envelope{RequestId: q.RequestID,
			ServerTick: t.Seq, Payload: &pb.Envelope_ShopView{ShopView: out}})
	}
}
