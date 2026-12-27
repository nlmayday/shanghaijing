package main

import (
	"slices"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// applyGroup keeps an ordered group's progress from an interact receipt
// (P2-A19): the done markers as the server lists them; a RESET empties it.
func (c *ch1State) applyGroup(g *pb.InteractGroupProgress) {
	if g == nil || g.GetGroupId() == "" {
		return
	}
	if g.GetOrderReset() {
		c.groups[g.GetGroupId()] = nil
		return
	}
	c.groups[g.GetGroupId()] = append([]string(nil), g.GetDoneMarkerIds()...)
}

// notePersonal marks a personal quest unit (P2-A20): the flag comes with
// the appearance and never changes.
func (c *ch1State) notePersonal(e *pb.EntityAppearance) {
	id := e.GetRef().GetEntityId()
	if slices.Contains(e.GetFlags(), pb.EntityFlag_ENTITY_FLAG_PERSONAL) {
		c.personal[id] = true
	} else {
		delete(c.personal, id)
	}
}

// applyChannel follows the bot's own observe channel (P2-A21).
func (c *ch1State) applyChannel(ev *pb.WorldEvent) bool {
	switch e := ev.GetEvent().(type) {
	case *pb.WorldEvent_ChannelStarted:
		if e.ChannelStarted.GetEntityId() == c.self && e.ChannelStarted.GetKind() == pb.ChannelKind_CHANNEL_KIND_OBSERVE {
			c.observing = e.ChannelStarted.GetChannelId()
		}
	case *pb.WorldEvent_ChannelInterrupted:
		if e.ChannelInterrupted.GetEntityId() == c.self && e.ChannelInterrupted.GetKind() == pb.ChannelKind_CHANNEL_KIND_OBSERVE {
			c.observing = 0
			c.observeBroken++
		}
	case *pb.WorldEvent_ChannelCompleted:
		if e.ChannelCompleted.GetEntityId() == c.self && e.ChannelCompleted.GetKind() == pb.ChannelKind_CHANNEL_KIND_OBSERVE {
			c.observing = 0
			c.observeDone++
		}
	default:
		return false
	}
	return true
}

// applyTracker applies a tracker update by quest ID.
func (c *ch1State) applyTracker(u *pb.QuestTrackerUpdate) {
	for _, q := range u.GetUpserts() {
		c.quests[q.GetQuestId()] = q
	}
	c.noteRemoved(u.GetRemovedQuestIds())
	for _, id := range u.GetRemovedQuestIds() {
		delete(c.quests, id)
	}
}

// noteRemoved remembers the quests the tracker dropped (handed in,
// delivered on completion or abandoned) for the bot to judge.
func (c *ch1State) noteRemoved(ids []string) {
	for _, id := range ids {
		if _, ok := c.quests[id]; ok {
			c.removed = append(c.removed, id)
		}
	}
}

func (c *ch1State) takeRemoved() []string {
	r := c.removed
	c.removed = nil
	return r
}

// applyWalletEntries turns pushed wallet gains with a quest source into
// events (quest rewards delivered without a hand-in come only this way;
// a hand-in's own result carries its grants). Each entry counts once.
func (c *ch1State) applyWalletEntries(v *pb.AssetViewSync, at time.Time) {
	for _, w := range v.GetWalletEntries() {
		if c.walletSeen[w.GetEntryId()] {
			continue
		}
		c.walletSeen[w.GetEntryId()] = true
		if w.GetDirection() == pb.WalletDirection_WALLET_DIRECTION_GAIN && w.GetSourceClass() == pb.SourceClass_SOURCE_CLASS_QUEST {
			c.events = append(c.events, ch1Event{at: at, stone: w.GetAmount(), currency: w.GetCurrencyId(), source: w.GetSourceClass()})
		}
	}
}
