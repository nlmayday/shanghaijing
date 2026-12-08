package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Recall (P2-A15; 02_requirements/09 §7, DEC-2026-158, ISS-197). The
// recall key starts a free channel whose length is configured
// (npc/recall_rules); it cannot start in combat, dead, handing off or
// while another channel runs. Effective hostile damage, moving and casting
// interrupt it, Esc (RecallCancel) and pressing the key again cancel it,
// each as its rule's interrupt_on says; every such interruption starts the
// rule's interrupt cooldown (absolute expiry in the cooldown table, saved
// and carried across maps). Death and leaving the map end it without a
// cooldown (not in 09 §7). A completed channel lands the player at the
// camp of its region.
//
// 待裁决 (the sources do not say; the conservative reading is used):
//   - the camp's landing point: no table names it, so it is the map's
//     respawn point nearest to the player (the respawn rule's camp point;
//     in P2 every region is one map). A map without a respawn point (the
//     city) refuses recall with RECALL_NOT_ALLOWED;
//   - Esc and pressing the key again count as interruptions with the
//     cooldown, like moving (ISS-197 lists them with moving);
//   - damage fully absorbed by a shield counts as effective damage;
//   - control effects without damage do not interrupt (09 §7 does not
//     list them).

// RecallRequest is a completed recall handed to Config.RecallTo: the
// position transaction (reason RECALL) to commit before the landing.
// Channel is the completed channel's ID (the transaction's request ID is
// built from it); Tick the loop's tick.
type RecallRequest struct {
	Character port.CharacterID
	Channel   uint64
	Landing   geom.Pt
	Tick      uint64
}

// RecallCommitted ends the wait of recall q: with a zero code its
// position committed and the player lands; otherwise it stays and is told
// the code. The player waits as handing off (EndHandoff's mark).
func (s *Scene) RecallCommitted(t zone.Tick, q RecallRequest, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok || !e.Handoff {
		return
	}
	e.Handoff = false
	if code != 0 {
		s.replyID(t, e, "", code)
		return
	}
	_ = s.Teleport(t, e, q.Landing)
}

// recallCommand handles RecallStart and RecallCancel; it reports whether
// cmd was one.
func (s *Scene) recallCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	var code pb.ErrorCode
	switch cmd.Envelope.GetPayload().(type) {
	case *pb.Envelope_RecallStart:
		code = s.recallStart(t, e)
	case *pb.Envelope_RecallCancel:
		code = s.recallCancel(t, e)
	default:
		return false
	}
	if code != 0 {
		s.reply(t, cmd, e, code)
	}
	return true
}

// recallStart starts the recall key's channel, or cancels it when it runs
// and the rule lets the key cancel (RECALL_AGAIN).
func (s *Scene) recallStart(t zone.Tick, e *entity.Entity) pb.ErrorCode {
	if e.Channel.Active() && e.Channel.Rule == string(travel.Hotkey) && s.channelEndsOn(e, travel.OnRecallAgain) {
		s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CANCEL)
		return 0
	}
	rule, ok := s.recallRule(travel.Hotkey)
	if !ok {
		return pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED
	}
	if code := s.recallCheck(e, rule); code != 0 {
		return code
	}
	s.startChannel(t, e, channelStart{kind: pb.ChannelKind_CHANNEL_KIND_RECALL, rule: string(rule.Kind), length: rule.Channel})
	return 0
}

// recallCancel cancels a recall channel (Esc) when its rule lets Esc
// cancel it.
func (s *Scene) recallCancel(t zone.Tick, e *entity.Entity) pb.ErrorCode {
	if !e.Channel.Active() || !s.channelEndsOn(e, travel.OnEscape) {
		return pb.ErrorCode_ERROR_CODE_RECALL_NOT_CHANNELING
	}
	s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CANCEL)
	return 0
}

// recallCheck is the start precondition shared by the recall key and the
// 归营符.
func (s *Scene) recallCheck(e *entity.Entity, rule travel.Rule) pb.ErrorCode {
	switch {
	case !e.Alive:
		return pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	case e.Handoff || e.Channel.Active() || s.talismanCommitting(e):
		return pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED
	}
	if cd, ok := e.Combat.CooldownOf(entity.RecallCooldownPrefix + string(rule.Kind)); ok && cd.ReadyAt > s.at {
		return pb.ErrorCode_ERROR_CODE_RECALL_ON_COOLDOWN
	}
	if s.recallBlocked(e, rule) {
		return pb.ErrorCode_ERROR_CODE_RECALL_IN_COMBAT
	}
	if _, ok := s.campFor(e); !ok {
		return pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED
	}
	return 0
}

// recallBlocked reports a blocked state of rule that e is in (only
// IN_COMBAT is checked; the other states' systems are not built).
func (s *Scene) recallBlocked(e *entity.Entity, rule travel.Rule) bool {
	for _, b := range rule.Blocked {
		if b == travel.BlockedInCombat && s.InCombat(e) {
			return true
		}
	}
	return false
}

func (s *Scene) recallRule(k travel.Kind) (travel.Rule, bool) {
	if s.cfg.Recall == nil {
		return travel.Rule{}, false
	}
	return s.cfg.Recall.Of(k)
}

// channelEndsOn reports that e's channel's rule ends it on on.
func (s *Scene) channelEndsOn(e *entity.Entity, on travel.Interrupt) bool {
	rule, ok := s.recallRule(travel.Kind(e.Channel.Rule))
	return ok && rule.On[on]
}

// interruptOn interrupts e's channel with reason when its rule ends it on
// on (the hooks: moving, casting, effective hostile damage).
func (s *Scene) interruptOn(t zone.Tick, e *entity.Entity, on travel.Interrupt, reason pb.ChannelInterruptReason) {
	if e.Channel.Active() && s.channelEndsOn(e, on) {
		s.interruptChannel(t, e, reason)
	}
}

// channelOnCast is the casting hook: a cast started.
func (s *Scene) channelOnCast(t zone.Tick, e *entity.Entity) {
	s.interruptOn(t, e, travel.OnCast, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CAST)
}

// channelOnHit is the damage hook: tgt took amount (HP and shield) from
// another entity atk (effective hostile damage, 09 §7).
func (s *Scene) channelOnHit(t zone.Tick, atk, tgt *entity.Entity, amount int64) {
	if tgt == nil || amount <= 0 || atk != nil && atk.ID == tgt.ID {
		return
	}
	s.interruptOn(t, tgt, travel.OnHit, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DAMAGE)
}

// channelOnDeath is the death hook: the channel ends without a cooldown.
func (s *Scene) channelOnDeath(t zone.Tick, e *entity.Entity) {
	if e.Channel.Active() {
		s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DEATH)
	}
}

// interruptChannel ends e's channel early. Every reason but death and
// leaving the map starts the rule's interrupt cooldown.
func (s *Scene) interruptChannel(t zone.Tick, e *entity.Entity, reason pb.ChannelInterruptReason) {
	var ready num.Millis
	rule, ok := s.recallRule(travel.Kind(e.Channel.Rule))
	cools := reason != pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DEATH &&
		reason != pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_MAP_CHANGE
	if ok && cools && rule.InterruptCooldown > 0 {
		ready = t.At + rule.InterruptCooldown
		e.Combat.SetCooldown(entity.Cooldown{Skill: entity.RecallCooldownPrefix + string(rule.Kind), ReadyAt: ready,
			Total: rule.InterruptCooldown})
	}
	held := e.Channel.Held
	s.endChannel(t, e, reason, ready)
	if held != nil {
		s.dropTalisman(t, e, held)
	}
}

// completeChannel completes e's channel (its end time came): the success
// cooldown when the rule has one, then the landing at the camp.
func (s *Scene) completeChannel(t zone.Tick, e *entity.Entity) {
	var ready num.Millis
	rule, ok := s.recallRule(travel.Kind(e.Channel.Rule))
	if ok && rule.SuccessCooldown > 0 {
		ready = t.At + rule.SuccessCooldown
		e.Combat.SetCooldown(entity.Cooldown{Skill: entity.RecallCooldownPrefix + string(rule.Kind), ReadyAt: ready,
			Total: rule.SuccessCooldown})
	}
	id, held := e.Channel.ID, e.Channel.Held
	s.endChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_UNSPECIFIED, ready)
	if held != nil { // the 归营符 lands once its use committed (talisman.go)
		s.releaseTalisman(t, e, id, held)
		return
	}
	s.recallLand(t, e, id)
}

// recallLand puts e at its region's camp landing point: through the
// position transaction when the world commits one (RecallTo), at once
// otherwise.
func (s *Scene) recallLand(t zone.Tick, e *entity.Entity, channel uint64) {
	p, ok := s.campFor(e)
	if !ok {
		return
	}
	if s.cfg.RecallTo == nil {
		_ = s.Teleport(t, e, p)
		return
	}
	e.Handoff = true
	s.cfg.RecallTo(RecallRequest{Character: e.Character, Channel: channel, Landing: p, Tick: t.Seq})
}

// campFor is the camp landing point of e's region (待裁决: the map's
// respawn point nearest to e).
func (s *Scene) campFor(e *entity.Entity) (geom.Pt, bool) {
	sp, ok := s.nearestRespawn(e.Move.Pos())
	return sp.Center, ok
}

// dropChannel clears e's channel without telling anyone (e leaves the
// map: channels are not saved, DEC-2026-108). A held 归营符 use is not
// answered (the gate forgets the character with it); a use committing
// still consumes, and the player, gone, does not land.
func (s *Scene) dropChannel(e *entity.Entity) {
	e.Channel = entity.Channel{}
	delete(s.talismans, e.Character)
}
