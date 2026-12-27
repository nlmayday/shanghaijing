package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/observe"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Hold-to-observe (P2-A21; observe package; 03_content/08 §2 SQ105 对残像或
// 野外 M106 使用观察交互并坚持 15 秒, 03_content/11 §2 SQ105 M01 坚持观察，
// 别攻击). An InteractRequest naming an entity (target_entity_id) asks to
// observe it: a living monster the player can see (not another player's
// personal unit) whose template an observation lists, whose mechanic
// event an unfinished objective of the player waits for, within the
// observation's range; the player alive, not channelling, not handing
// off. An accepted hold is a channel (kind OBSERVE) timed by the server
// with absolute times; the receipt answers at once with its channel ID.
//
// Breaks (the task's list): moving out of the range (the player or the
// target walking away; walking inside it does not), casting a skill or
// attacking (any cast start, basic attacks included), hard control (the
// channel rule of ISS-274④), death and the player's own cancel
// (RecallCancel, reason CANCEL; ISS-367⑤); the target dying or leaving the
// map ends it too (TARGET_LOST: nothing is left to observe). Damage taken
// is not a break. A broken hold keeps no progress and costs no cooldown;
// leaving the map drops it silently like every channel. When the hold
// completes the player is handed one MECHANIC fact of the observation's
// mechanic event (the quest book counts it for the objective waiting).
// The hold only reads the target: no threat, no first hit, no claim, so a
// wild monster's pool, ownership and drops are untouched.

// observeCommand judges an InteractRequest naming an entity; it reports
// whether cmd was one.
func (s *Scene) observeCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetInteractRequest()
	if in == nil || in.GetTargetEntityId() == 0 {
		return false
	}
	target := entity.ID(in.GetTargetEntityId())
	d, code := s.observeCheck(e, target)
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.startChannel(t, e, channelStart{kind: pb.ChannelKind_CHANNEL_KIND_OBSERVE, length: d.Duration,
			requestID: cmd.Envelope.GetRequestId(), target: target, mechanic: d.Mechanic, rangeMM: d.Range})
	}
	s.observeReceipt(t, e, cmd.Envelope.GetRequestId(), target, code)
	return true
}

// observeCheck is the observation of target e may start, or the code
// refusing it.
func (s *Scene) observeCheck(e *entity.Entity, target entity.ID) (observe.Def, pb.ErrorCode) {
	tgt, ok := s.ents.Get(target)
	switch {
	case !ok || tgt.Kind != entity.Monster || !tgt.Alive || entity.Apart(e, tgt):
		return observe.Def{}, pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND
	case !e.Alive:
		return observe.Def{}, pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	case e.Channel.Active():
		return observe.Def{}, pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING
	case e.Handoff:
		return observe.Def{}, pb.ErrorCode_ERROR_CODE_WORLD_BUSY
	case !e.Skills.QuestsLoaded:
		return observe.Def{}, pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET
	}
	d, ok := s.cfg.Observations.For(tgt.Template, func(m string) bool {
		return e.Skills.Quests.Watching(port.QuestMechanic, m)
	})
	switch {
	case !ok:
		return observe.Def{}, pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET
	case !within(e.Move.Pos(), tgt.Move.Pos(), d.Range):
		return observe.Def{}, pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_OUT_OF_RANGE
	}
	return d, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// observeReceipt answers an observation request: accepted with the hold's
// channel for code UNSPECIFIED, else refused with code.
func (s *Scene) observeReceipt(t zone.Tick, e *entity.Entity, requestID string, target entity.ID, code pb.ErrorCode) {
	if s.cfg.Downlink == nil || e.Conn == "" {
		return
	}
	r := &pb.InteractReceipt{Accepted: code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED, ErrorCode: code,
		TargetEntityId: uint64(target)}
	if r.Accepted {
		r.ChannelId = e.Channel.ID
	}
	s.sendLogged(e.Character, e.Conn, requestID, "observe receipt not sent",
		&pb.Envelope{RequestId: requestID, ServerTick: t.Seq, Payload: &pb.Envelope_InteractReceipt{InteractReceipt: r}})
}

// observing reports a hold-to-observe in progress.
func observing(e *entity.Entity) bool {
	return e.Channel.Active() && e.Channel.Kind == pb.ChannelKind_CHANNEL_KIND_OBSERVE
}

// observeHold checks e's hold (timeline phase, before its completion): the
// target gone or dead, or out of range, breaks it. It reports whether the
// hold goes on.
func (s *Scene) observeHold(t zone.Tick, e *entity.Entity) bool {
	tgt, ok := s.ents.Get(e.Channel.Target)
	switch {
	case !ok || !tgt.Alive || entity.Apart(e, tgt):
		s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_TARGET_LOST)
		return false
	case !within(e.Move.Pos(), tgt.Move.Pos(), e.Channel.Range):
		s.interruptChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_OUT_OF_RANGE)
		return false
	}
	return true
}

// completeObserve completes e's hold: ChannelCompleted, then the MECHANIC
// fact (rooted on the channel and its completion time).
func (s *Scene) completeObserve(t zone.Tick, e *entity.Entity) {
	id, mechanic := e.Channel.ID, e.Channel.Mechanic
	s.endChannel(t, e, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_UNSPECIFIED, 0)
	s.questFact(e, QuestFact{Kind: port.QuestMechanic, Ref: mechanic, Map: s.cfg.MapID, At: t.At, Root: id})
}

// channelStartedFor is the ChannelStarted onlookers get: an observation's
// target stays with the player (an onlooker may not see it, ISS-366).
func channelStartedFor(e *entity.Entity, mine bool) *pb.WorldEvent {
	c := wsync.ChannelStarted(e)
	if !mine {
		c.TargetEntityId = 0
	}
	return &pb.WorldEvent{Event: &pb.WorldEvent_ChannelStarted{ChannelStarted: c}}
}
