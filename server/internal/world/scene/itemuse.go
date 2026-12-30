package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/itemuse"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Consumable use (P2-A16; 02_requirements/24 §3.1). An ITEM_USE is an
// asset command: the loop checks it (the template's cooldown group, a use
// still in flight) before anything is marked, the kernel consumes the item
// in one transaction, and only a committed use, reported once by the
// gateway, starts the group cooldown and applies the template's effect.

// CooldownGroupPrefix keys a cooldown group in the cooldown table
// ("group:CONSUMABLE"): it is saved and carried across maps like the skill
// cooldowns (absolute expiry) and sent in CooldownSync and SelfState with
// this key (the client shows potion cooldowns by the prefix).
const CooldownGroupPrefix = "group:"

// ItemRules are the use rules of the consumables the loop applies
// (world/itemuse).
type ItemRules interface {
	Use(template string) (itemuse.Rule, bool)
	GroupCooldown(template string) (itemuse.Group, bool)
}

// usePrecheck checks an ITEM_USE: an item no relayed view named is
// refused (the loop could not apply its effect after the commit); a
// consumable with a use rule needs the character alive, no other use in
// flight and its cooldown group ready. Other uses go to the kernel, which
// refuses what may not be used (use_closed).
func (s *Scene) usePrecheck(c port.CharacterID, ac *pb.AssetCommand) pb.ErrorCode {
	if s.cfg.Items == nil {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	tp, known := s.cfg.Assets.TemplateOf(c, ac.GetItemUse().GetItemId())
	if !known {
		return pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE
	}
	u, ok := s.cfg.Items.Use(tp)
	if !ok {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	e, inMap := s.ents.ByCharacter(c)
	switch {
	case !inMap || !e.Alive:
		return pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE
	case ac.GetItemUse().GetAmount() > 1:
		return pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID
	case s.cfg.Assets.PendingUse(c):
		return pb.ErrorCode_ERROR_CODE_ASSET_PENDING
	}
	if cd, ok := e.Combat.CooldownOf(CooldownGroupPrefix + u.Group); ok && cd.ReadyAt > s.at {
		return pb.ErrorCode_ERROR_CODE_BAG_ITEM_ON_COOLDOWN
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// itemUsed runs on the loop once the kernel committed an ITEM_USE of
// template: the group cooldown starts (absolute expiry) and the effect is
// applied with the item's realm. A character that died or left meanwhile
// gets nothing (the item stays consumed).
func (s *Scene) itemUsed(c port.CharacterID, ac *pb.AssetCommand, template string) {
	if s.talismanUsed(c, ac, template) || s.cfg.Items == nil {
		return
	}
	u, ok := s.cfg.Items.Use(template)
	e, inMap := s.ents.ByCharacter(c)
	if !ok || !inMap || !e.Alive {
		return
	}
	t := s.now()
	s.startGroupCooldown(t, e, u.Group, u.Cooldown)
	item, err := realm.TierMultiplier(s.cfg.Skills.Book().Realm(), u.Tier)
	if err != nil {
		s.fight.errs++
		return
	}
	if err := s.applyItemEffect(t, e, u.Effect, item); err != nil {
		s.fight.errs++
	}
}

// holderRealm is e's economy multiplier (its major realm's radicand; 1
// when the realm is unknown).
func (s *Scene) holderRealm(e *entity.Entity) num.RealmRadicand {
	if s.cfg.Skills == nil {
		return 1
	}
	r, err := realm.RealmMultiplier(s.cfg.Skills.Book().Realm(), e.Attrs.Anchors().Realm)
	if err != nil || !r.Valid() {
		return 1
	}
	return r
}

// startGroupCooldown starts e's cooldown group (absolute expiry) and tells
// the player.
func (s *Scene) startGroupCooldown(t zone.Tick, e *entity.Entity, group string, length num.Millis) {
	key := CooldownGroupPrefix + group
	e.Combat.SetCooldown(entity.Cooldown{Skill: key, ReadyAt: t.At + length, Total: length})
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CooldownSync{CooldownSync: &pb.CooldownSync{
		Cooldowns: []*pb.CooldownEntry{{SkillId: key, ReadyAtUnixMs: int64(t.At + length), TotalMs: uint32(length)}}}}}})
}

// groupCooldownCode is BAG_ITEM_ON_COOLDOWN while template's cooldown
// group (when it names one) runs for e.
func (s *Scene) groupCooldownCode(e *entity.Entity, template string) pb.ErrorCode {
	if s.cfg.Items == nil {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	g, ok := s.cfg.Items.GroupCooldown(template)
	if !ok {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	if cd, ok := e.Combat.CooldownOf(CooldownGroupPrefix + g.Group); ok && cd.ReadyAt > s.at {
		return pb.ErrorCode_ERROR_CODE_BAG_ITEM_ON_COOLDOWN
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}
