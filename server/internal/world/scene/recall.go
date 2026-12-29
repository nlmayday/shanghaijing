package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Recall (P2-A15; 02_requirements/09 §7, DEC-2026-158, ISS-197). The
// recall key starts a free channel whose length is configured
// (npc/recall_rules); it cannot start in combat, dead, handing off or
// while another channel runs. Effective hostile damage (a shield's
// absorption included, ISS-274③), moving and casting interrupt it, Esc
// (RecallCancel) and pressing the key again cancel it, each as its rule's
// interrupt_on says; a hard control landing interrupts every channel
// (ISS-274④: a status whose dictionary row sets interrupts_channel; soft
// control such as root and slow does not). Only damage and hard control
// start the rule's interrupt cooldown (absolute expiry in the cooldown
// table, saved and carried across maps); moving, casting, Esc and the key
// again are the player's own cancel and cost nothing (ISS-274② with its
// supplement). Death and leaving the map end it without a cooldown. A
// completed channel lands the player at the camp of its region.
//
// The camp (ISS-274①, ISS-279①): a map whose recall_mode is FORBIDDEN
// refuses with RECALL_NOT_ALLOWED, IN_CITY with RECALL_ALREADY_IN_TOWN
// (both only when configured); otherwise (CAMP, or the mode omitted) the
// map's camp_point_id marker, or its respawn point nearest to the player
// until D05 fills camp_point_id.

// RecallRequest is a completed recall handed to Config.RecallTo: the
// position transaction (reason RECALL) to commit before the landing.
// Channel is the completed channel's ID (the transaction's request ID is
// built from it); Tick the loop's tick. UseRequestID is the committed
// 归营符 use that paid for the landing (empty for the recall key): when the
// position fails the world refunds one talisman for it (ISS-275①).
type RecallRequest struct {
	Character    port.CharacterID
	Channel      uint64
	Landing      geom.Pt
	Tick         uint64
	UseRequestID string
}

// RecallCommitted ends the wait of recall q: with a zero code its
// position committed and the player lands; otherwise it stays and is told
// the code. The player waits as handing off (EndHandoff's mark). Only the
// recall q names ends: a late duplicate, or an older recall's outcome
// while a newer one waits, changes nothing (ISS-395).
func (s *Scene) RecallCommitted(t zone.Tick, q RecallRequest, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok || !e.Handoff || e.HandoffID != 0 || s.recallWaiting(q.Character, q.Channel) == nil {
		return
	}
	delete(s.handoffs, q.Character)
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

// recallCancel cancels the cancellable channel (Esc): a recall channel
// whose rule lets Esc cancel it, and a hold-to-observe (ISS-367⑤, 总指挥
// 2026-12-28; observing has no recall rule).
func (s *Scene) recallCancel(t zone.Tick, e *entity.Entity) pb.ErrorCode {
	if !e.Channel.Active() || !observing(e) && !s.channelEndsOn(e, travel.OnEscape) {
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
	if code := s.recallBlocked(e, rule); code != 0 { // the exit block registry (exitblocks.go)
		return code
	}
	_, code := s.campFor(e)
	return code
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
	if observing(e) { // casting or attacking breaks a hold-to-observe (P2-A21)
		s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CAST)
		return
	}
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

// channelOnStatus is the status hook: status landed on e. A status whose
// dictionary row breaks channels (hard control, ISS-274④) interrupts any
// channel; the rule's interrupt_on has no control entry, the ruling holds
// for every channel.
//
// Review this when a channel configured as uninterruptible appears (some
// boss skills, for example): "hard control interrupts every channel" was
// ruled while no such channel existed (ISS-279).
func (s *Scene) channelOnStatus(t zone.Tick, e *entity.Entity, status string) {
	if !e.Channel.Active() {
		return
	}
	if sd, ok := s.statusDef(status); ok && sd.InterruptsChannel {
		s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CONTROL)
	}
}

// coolsDown reports the interruptions that start the interrupt cooldown:
// damage and hard control; the player's own moving, casting and cancel do
// not (ISS-274②), nor death and leaving the map.
func coolsDown(reason pb.ChannelInterruptReason) bool {
	return reason == pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DAMAGE ||
		reason == pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CONTROL
}

// channelOnDeath is the death hook: the channel ends without a cooldown.
func (s *Scene) channelOnDeath(t zone.Tick, e *entity.Entity) {
	if e.Channel.Active() {
		s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DEATH)
	}
}

// interruptChannel ends e's channel early; damage and hard control start
// the rule's interrupt cooldown (coolsDown).
func (s *Scene) interruptChannel(t zone.Tick, e *entity.Entity, reason pb.ChannelInterruptReason) {
	var ready num.Millis
	rule, ok := s.recallRule(travel.Kind(e.Channel.Rule))
	if ok && coolsDown(reason) && rule.InterruptCooldown > 0 {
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
	s.recallLand(t, e, id, "")
}

// recallLand puts e at its region's camp landing point: through the
// position transaction when the world commits one (RecallTo), at once
// otherwise. use is the committed 归营符 use that paid for it ("" for the
// recall key). A talisman spent where the camp is no longer available is
// refunded (CAMP_UNAVAILABLE, ISS-275① 补充).
func (s *Scene) recallLand(t zone.Tick, e *entity.Entity, channel uint64, use string) {
	p, code := s.campFor(e)
	if code != 0 {
		s.refundTalisman(e.Character, use, pb.RefundReason_REFUND_REASON_CAMP_UNAVAILABLE)
		return
	}
	p = s.standAt(e.Character, p, mapdata.Spot{}, snapRecall)
	if s.cfg.RecallTo == nil {
		_ = s.Teleport(t, e, p)
		return
	}
	e.Handoff = true
	q := RecallRequest{Character: e.Character, Channel: channel, Landing: p, Tick: t.Seq, UseRequestID: use}
	s.awaitHandoff(int64(t.At), HandoffQuery{Character: e.Character, Recall: true, RecallReq: q})
	s.cfg.RecallTo(q)
}

// campFor is the camp landing point of e's region (ISS-274①, ISS-279①):
// refused where recall is forbidden (RECALL_NOT_ALLOWED) or in a town
// (RECALL_ALREADY_IN_TOWN); else the configured camp; otherwise the map's
// respawn point nearest to e, refused when the map has none
// (RECALL_NOT_ALLOWED).
func (s *Scene) campFor(e *entity.Entity) (geom.Pt, pb.ErrorCode) {
	switch {
	case s.cfg.RecallForbidden:
		return geom.Pt{}, pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED
	case s.cfg.Town:
		return geom.Pt{}, pb.ErrorCode_ERROR_CODE_RECALL_ALREADY_IN_TOWN
	case s.cfg.Camp != nil:
		return *s.cfg.Camp, 0
	}
	sp, ok := s.nearestRespawn(e.Move.Pos())
	if !ok {
		return geom.Pt{}, pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED
	}
	return sp.Center, 0
}

// dropChannel clears e's channel without telling anyone (e leaves the
// map: channels are not saved, DEC-2026-108). A held 归营符 use is not
// answered (the gate forgets the character with it); a use committing
// still consumes, and the player, gone, does not land: Leave had the gate
// watch it first, so a consumed one is refunded (talismanOrphaned).
func (s *Scene) dropChannel(e *entity.Entity) {
	e.Channel = entity.Channel{}
	delete(s.talismans, e.Character)
}
