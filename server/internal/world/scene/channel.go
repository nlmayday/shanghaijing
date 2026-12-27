package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The channel component (P2-A15; world_progress.proto): a player channels
// one thing at a time (recall, 归营符; P4's extraction reuses it). A
// channel starts, ends early with an interrupt reason, or completes when
// its end time comes in the timeline phase. Every step is told to the
// player and whoever sees it (ChannelStarted, ChannelInterrupted,
// ChannelCompleted); the player's own copy of an interruption or a
// completion carries the cooldown expiry. Channels are not saved: leaving
// the map interrupts it (DEC-2026-108).

// channelStart describes a channel about to start.
type channelStart struct {
	kind      pb.ChannelKind
	rule      string
	length    num.Millis
	itemID    string
	requestID string
	held      *pb.AssetCommand
	// target, mechanic and rangeMM: a hold-to-observe's (P2-A21).
	target   entity.ID
	mechanic string
	rangeMM  num.Millimetres
}

// startChannel starts c on e at t and announces it.
func (s *Scene) startChannel(t zone.Tick, e *entity.Entity, c channelStart) {
	s.channelSeq++
	e.Channel = entity.Channel{ID: s.channelSeq, Kind: c.kind, Rule: c.rule, StartedAt: t.At, EndsAt: t.At + c.length,
		ItemID: c.itemID, RequestID: c.requestID, Held: c.held, Target: c.target, Mechanic: c.mechanic, Range: c.rangeMM}
	if c.target == 0 {
		s.Emit(t, wsync.Event{Subject: e.ID, Msg: channelStartedFor(e, true)})
		return
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: channelStartedFor(e, true)})
	s.Emit(t, wsync.Event{Subject: e.ID, Others: true, Msg: channelStartedFor(e, false)})
}

// endChannel clears e's channel and announces how it ended: an interrupt
// reason, or the completion when reason is unspecified. ready is the
// cooldown expiry put in the player's own copy (0 none).
func (s *Scene) endChannel(t zone.Tick, e *entity.Entity, reason pb.ChannelInterruptReason, ready num.Millis) {
	ch := e.Channel
	e.Channel = entity.Channel{}
	mine, theirs := channelEnd(e, ch, reason, ready), channelEnd(e, ch, reason, 0)
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: mine})
	s.Emit(t, wsync.Event{Subject: e.ID, Others: true, Msg: theirs})
}

func channelEnd(e *entity.Entity, ch entity.Channel, reason pb.ChannelInterruptReason, ready num.Millis) *pb.WorldEvent {
	if reason == pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_UNSPECIFIED {
		return &pb.WorldEvent{Event: &pb.WorldEvent_ChannelCompleted{ChannelCompleted: &pb.ChannelCompleted{
			EntityId: uint64(e.ID), ChannelId: ch.ID, Kind: ch.Kind, CooldownReadyAtUnixMs: int64(ready)}}}
	}
	return &pb.WorldEvent{Event: &pb.WorldEvent_ChannelInterrupted{ChannelInterrupted: &pb.ChannelInterrupted{
		EntityId: uint64(e.ID), ChannelId: ch.ID, Reason: reason, Kind: ch.Kind, CooldownReadyAtUnixMs: int64(ready)}}}
}

// channels completes the channels whose end time came (timeline phase);
// a hold-to-observe is first checked for its breaks (P2-A21).
func (s *Scene) channels(t zone.Tick) {
	for _, e := range s.ents.All() {
		if !e.Channel.Active() {
			continue
		}
		if observing(e) {
			if s.observeHold(t, e) && t.At >= e.Channel.EndsAt {
				s.completeObserve(t, e)
			}
			continue
		}
		if t.At >= e.Channel.EndsAt {
			s.completeChannel(t, e)
		}
	}
}

// channeling reports a channel (recall, 归营符) in progress: the NPC
// requirement NOT_CHANNELING (P2-A17 待接⑥).
func (*Scene) channeling(e *entity.Entity) bool { return e.Channel.Active() }

// transferring reports a character handing off to another map (region
// exit or teleport, P2-A14): the NPC requirement NOT_MAP_TRANSFER.
func (*Scene) transferring(e *entity.Entity) bool { return e.Handoff }
