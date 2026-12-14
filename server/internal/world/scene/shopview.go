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
// them, commandService); the view carries the first one unmet at opening
// as purchase_blocked_reason (总指挥 2026-12-14), a snapshot not pushed again.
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
// service ID), and Blocked, the purchase_blocked_reason judged on the loop
// when the request came in (purchaseBlocked).
type ShopViewRequest struct {
	Character port.CharacterID
	RequestID string
	NPC       uint64
	ShopID    string
	Blocked   pb.ErrorCode
}

// shopViewCommand handles ShopViewRequest; it reports whether cmd was one.
func (s *Scene) shopViewCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetShopViewRequest()
	if in == nil {
		return false
	}
	sv, ok := s.ownShopInReach(e, in.GetNpcEntityId(), in.GetShopId())
	switch {
	case !ok:
		s.reply(t, cmd, e, codeOutOfRange)
	case s.cfg.ViewShop == nil:
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
	default:
		s.cfg.ViewShop(ShopViewRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId(),
			NPC: in.GetNpcEntityId(), ShopID: in.GetShopId(), Blocked: s.purchaseBlocked(e, sv)})
	}
	return true
}

// purchaseBlocked is the snapshot of why e cannot buy at shop service sv
// now (总指挥 2026-12-14): the purchase precheck's own state judgement
// (commandService) — sv's state requirements but NO_OPEN_ASSET_TRANSACTION
// — first unmet code, UNSPECIFIED when a purchase would pass. A later
// change of state is not pushed; the purchase is checked again.
func (s *Scene) purchaseBlocked(e *entity.Entity, sv npc.Service) pb.ErrorCode {
	return s.unmetExcept(e, sv.Requires, npc.NoOpenAssetTransaction)
}

// ownShopInReach returns the SHOP service shop of NPC id when it is within
// its distance of e.
func (s *Scene) ownShopInReach(e *entity.Entity, id uint64, shop string) (npc.Service, bool) {
	st, isNPC := s.npcs[entity.ID(id)]
	n, there := s.ents.Get(entity.ID(id))
	if id == 0 || shop == "" || !isNPC || !there {
		return npc.Service{}, false
	}
	for _, sv := range st.Services {
		if sv.Type == npc.Shop && sv.ID == shop && within(e.Move.Pos(), n.Move.Pos(), sv.Distance) {
			return sv, true
		}
	}
	return npc.Service{}, false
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
	out.PurchaseBlockedReason = q.Blocked
	if s.cfg.Downlink != nil && e.Conn != "" {
		s.sendLogged(e.Character, e.Conn, q.RequestID, "shop view not sent", &pb.Envelope{RequestId: q.RequestID,
			ServerTick: t.Seq, Payload: &pb.Envelope_ShopView{ShopView: out}})
	}
}
