package scene

import (
	"slices"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 归营符 (P2-A16; 02_requirements/24 §3.1, §6; P2 README: consumed when
// its channel completes). Using the talisman is an ITEM_USE asset command
// the loop takes before the kernel sees it: it checks the start like the
// recall key (the talisman rule of npc/recall_rules) and channels holding
// the command. The channel ends on the same events as recall (the rule's
// interrupt_on, and hard control). An interrupted channel refuses the held
// command through the kernel with CHANNEL_INTERRUPTED (ISS-275②), so
// nothing is consumed (FR-TELE-001: a failure charges nothing) and a
// resend gets the same answer; the interrupt cooldown starts only on
// damage and hard control, the player's own moving or cancel costs neither
// the talisman nor a cooldown (ISS-274② supplement). A completed channel
// hands the command to the kernel; once the consumption committed the
// player lands at the camp the way the recall key does (the position
// transaction, reason RECALL).
//
// The consumption and the position are two transactions (the kernel's
// ITEM_USE, then the B line's position transaction). The landing request
// carries the use's request ID; when the position then fails the world
// refunds one talisman outside the loop (ISS-275①, world/talisman_refund.go)
// and ends it here (TalismanRefunded).
//
// The template's CONSUMABLE cooldown group (ISS-275③) is checked at the
// start like a potion's (BAG_ITEM_ON_COOLDOWN, refused through the kernel)
// and started when the consumption commits and the player lands; an
// interrupted or refunded use starts none.
//
// Still open:
//   - neither the recall key nor another talisman starts a channel while
//     a completed talisman's use commits (one relocation at a time).

// talismanInterrupted is the code an interrupted talisman use is refused
// with (ISS-275②: every interrupted channel).
const talismanInterrupted = pb.ErrorCode_ERROR_CODE_CHANNEL_INTERRUPTED

// talismanDefer is the gate's defer hook: it takes an ITEM_USE of an item
// whose template a recall rule consumes, and starts its channel or
// refuses it. A resend of the use being channelled is taken silently.
func (s *Scene) talismanDefer(_ uint64, c port.CharacterID, ac *pb.AssetCommand) (bool, pb.ErrorCode) {
	if ac.GetOperation() != pb.AssetOperation_ASSET_OPERATION_ITEM_USE || s.cfg.Recall == nil {
		return false, 0
	}
	tp, ok := s.cfg.Assets.TemplateOf(c, ac.GetItemUse().GetItemId())
	if !ok {
		return false, 0 // usePrecheck refuses an unknown item
	}
	rule, ok := s.cfg.Recall.ByItem(tp)
	if !ok {
		return false, 0
	}
	e, inMap := s.ents.ByCharacter(c)
	switch {
	case !inMap:
		return true, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE
	case e.Channel.Active() && e.Channel.RequestID == ac.GetRequestId():
		return true, 0
	}
	if code := s.usePrecheck(c, ac); code != 0 {
		return true, code
	}
	if code := s.groupCooldownCode(e, tp); code != 0 {
		return true, code
	}
	if code := s.recallCheck(e, rule); code != 0 {
		return true, code
	}
	s.startChannel(s.now(), e, channelStart{kind: pb.ChannelKind_CHANNEL_KIND_CAMP_TALISMAN, rule: string(rule.Kind),
		length: rule.Channel, itemID: ac.GetItemUse().GetItemId(), requestID: ac.GetRequestId(), held: ac})
	return true, 0
}

// talismanWait is a completed talisman channel whose use is committing:
// the channel (the position transaction's request ID is built from it)
// and the use's request ID (the refund's, ISS-275①).
type talismanWait struct {
	channel uint64
	use     string
}

// releaseTalisman hands a completed talisman channel's use to the kernel.
func (s *Scene) releaseTalisman(t zone.Tick, e *entity.Entity, channel uint64, held *pb.AssetCommand) {
	if s.talismans == nil {
		s.talismans = map[port.CharacterID]talismanWait{}
	}
	s.talismans[e.Character] = talismanWait{channel: channel, use: held.GetRequestId()}
	s.cfg.Assets.Release(t.Seq, e.Character, held, int64(t.At))
}

// dropTalisman refuses an interrupted talisman channel's use: nothing is
// consumed.
func (s *Scene) dropTalisman(t zone.Tick, e *entity.Entity, held *pb.AssetCommand) {
	s.cfg.Assets.Drop(t.Seq, e.Character, held, int64(t.At), talismanInterrupted)
}

// TalismanRefund is a spent 归营符 that will not land (ISS-275① 补充),
// handed to Config.RefundTalisman: the player, the committed use (the
// refund's request ID is derived from it) and the reason.
type TalismanRefund struct {
	Character    port.CharacterID
	UseRequestID string
	Reason       pb.RefundReason
}

// talismanUsed runs for a committed use of template and reports whether
// it was a talisman: the player lands at its camp; when it died (DEATH),
// left or is handing off to another map (LEFT_MAP) meanwhile, or the camp
// is no longer available (CAMP_UNAVAILABLE, recallLand), the spent
// talisman is refunded instead.
func (s *Scene) talismanUsed(c port.CharacterID, ac *pb.AssetCommand, template string) bool {
	if s.cfg.Recall == nil {
		return false
	}
	if _, ok := s.cfg.Recall.ByItem(template); !ok {
		return false
	}
	w := s.talismans[c]
	delete(s.talismans, c)
	e, ok := s.ents.ByCharacter(c)
	switch {
	case !ok || e.Handoff:
		s.refundTalisman(c, ac.GetRequestId(), pb.RefundReason_REFUND_REASON_LEFT_MAP)
	case !e.Alive:
		s.refundTalisman(c, ac.GetRequestId(), pb.RefundReason_REFUND_REASON_DEATH)
	default:
		s.talismanGroupCooldown(e, template)
		s.recallLand(s.now(), e, w.channel, w.use)
	}
	return true
}

// talismanGroupCooldown starts the template's CONSUMABLE cooldown group
// once the consumption committed (ISS-275③; length from the template's
// cooldown_ms_ref, like a potion). A refunded talisman starts none.
func (s *Scene) talismanGroupCooldown(e *entity.Entity, template string) {
	if s.cfg.Items == nil {
		return
	}
	if g, ok := s.cfg.Items.GroupCooldown(template); ok {
		s.startGroupCooldown(s.now(), e, g.Group, g.Cooldown)
	}
}

// refundTalisman hands the refund of player c's spent use out of the loop.
func (s *Scene) refundTalisman(c port.CharacterID, use string, reason pb.RefundReason) {
	if s.cfg.RefundTalisman != nil && use != "" {
		s.cfg.RefundTalisman(TalismanRefund{Character: c, UseRequestID: use, Reason: reason})
	}
}

// watchTalisman keeps a leaving player's talisman use still committing
// watched by the gate (talismanOrphaned learns its outcome).
func (s *Scene) watchTalisman(e *entity.Entity) {
	if w, ok := s.talismans[e.Character]; ok && s.cfg.Assets != nil {
		s.cfg.Assets.Watch(e.Character, w.use)
	}
}

// talismanOrphaned is the gate's orphan hook: the use of a player who
// left while it committed was consumed, or may have been (UNKNOWN: the
// B line's refund finds out, it refuses a use that did not commit), so
// one is refunded (LEFT_MAP). A refused use consumed nothing.
func (s *Scene) talismanOrphaned(c port.CharacterID, ac *pb.AssetCommand, res *pb.AssetCommandResult) {
	switch res.GetResult() {
	case pb.AssetResult_ASSET_RESULT_SUCCESS, pb.AssetResult_ASSET_RESULT_UNKNOWN:
		s.refundTalisman(c, ac.GetRequestId(), pb.RefundReason_REFUND_REASON_LEFT_MAP)
	}
}

// TalismanRefunded ends the refund of player c's talisman (ISS-275①)
// with the refund's code (zero: refunded) and its result (nil when there
// is none): the bag view is reloaded and pushed (the refunded piece, or
// the bag as it stands when the outcome stayed unknown), and a refund
// refused for a full bag tells the player BAG_FULL (the kernel has
// audited it, asset.refund.failed; only without the reward stash wired).
// A refund that went to the reward stash because the bag was full (总指挥
// 2026-12-30: SUCCESS whose views carry PENDING_CLAIMS) reloads the bag
// and the stash and pushes the refund's result itself (operation
// ITEM_USE_REFUND, the grant line, the views) so the client can say where
// the talisman went. Other failures are the world's log only: the player
// was already told why it did not land.
func (s *Scene) TalismanRefunded(t zone.Tick, c port.CharacterID, code pb.ErrorCode, res *pb.AssetCommandResult) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok {
		return
	}
	if code == 0 && RefundStashed(res) {
		s.RefreshAssets(c, tutorialViews)
		s.pushRefund(t, e, res)
		return
	}
	s.RefreshAssets(c, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS})
	if code == pb.ErrorCode_ERROR_CODE_BAG_FULL {
		s.replyID(t, e, "", code)
	}
}

// RefundStashed reports a refund that went to the reward stash: SUCCESS
// with the PENDING_CLAIMS view in its result (总指挥 2026-12-30).
func RefundStashed(res *pb.AssetCommandResult) bool {
	return res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS &&
		slices.Contains(res.GetViews().GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS)
}

// pushRefund sends a stashed refund's result to the player as a notice
// (Envelope.asset_command_result is PAYLOAD_CLASS_NOTICE): the request ID
// is the refund's derived one, which the client never sent.
func (s *Scene) pushRefund(t zone.Tick, e *entity.Entity, res *pb.AssetCommandResult) {
	if s.cfg.Downlink == nil || e.Conn == "" {
		return
	}
	env := &pb.Envelope{RequestId: res.GetRequestId(), ServerTick: t.Seq,
		Payload: &pb.Envelope_AssetCommandResult{AssetCommandResult: proto.Clone(res).(*pb.AssetCommandResult)}}
	_ = s.cfg.Downlink.Send(e.Conn, port.Outbound{Envelope: env})
}

// talismanCommitting reports a completed talisman channel of e whose use
// is still committing in the kernel.
func (s *Scene) talismanCommitting(e *entity.Entity) bool {
	_, waiting := s.talismans[e.Character]
	return waiting && s.cfg.Assets != nil && s.cfg.Assets.PendingUse(e.Character)
}
