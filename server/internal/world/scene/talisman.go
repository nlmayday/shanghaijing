package scene

import (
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
// Still open:
//   - the template's CONSUMABLE cooldown group is a placeholder in
//     item_templates (no use rule in world/itemuse): no group cooldown
//     starts and none is checked; only the talisman interrupt cooldown
//     (ISS-275③, checked once potion cooldown groups are wired);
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

// talismanUsed runs for a committed use of template and reports whether
// it was a talisman: the player lands at its camp unless it died, left or
// is handing off meanwhile (the talisman stays spent).
func (s *Scene) talismanUsed(c port.CharacterID, template string) bool {
	if s.cfg.Recall == nil {
		return false
	}
	if _, ok := s.cfg.Recall.ByItem(template); !ok {
		return false
	}
	w := s.talismans[c]
	delete(s.talismans, c)
	if e, ok := s.ents.ByCharacter(c); ok && e.Alive && !e.Handoff {
		s.recallLand(s.now(), e, w.channel, w.use)
	}
	return true
}

// TalismanRefunded ends the refund of player c's talisman (ISS-275①)
// with the refund's code (zero: refunded): the bag view is reloaded and
// pushed (the refunded piece, or the bag as it stands when the outcome
// stayed unknown), and a refund refused for a full bag tells the player
// BAG_FULL (the kernel has audited it, asset.refund.failed). Other
// failures are the world's log only: the player was already told why it
// did not land.
func (s *Scene) TalismanRefunded(t zone.Tick, c port.CharacterID, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok {
		return
	}
	s.RefreshAssets(c, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS})
	if code == pb.ErrorCode_ERROR_CODE_BAG_FULL {
		s.replyID(t, e, "", code)
	}
}

// talismanCommitting reports a completed talisman channel of e whose use
// is still committing in the kernel.
func (s *Scene) talismanCommitting(e *entity.Entity) bool {
	_, waiting := s.talismans[e.Character]
	return waiting && s.cfg.Assets != nil && s.cfg.Assets.PendingUse(e.Character)
}
