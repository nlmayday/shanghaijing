package sync

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// ChannelStarted is e's channel in progress (P2-A15), nil without one:
// the ChannelStarted event and SelfState.channel on reconnect.
func ChannelStarted(e *entity.Entity) *pb.ChannelStarted {
	c := &e.Channel
	if !c.Active() {
		return nil
	}
	return &pb.ChannelStarted{EntityId: uint64(e.ID), Kind: c.Kind, ChannelId: c.ID, StartedAtUnixMs: int64(c.StartedAt),
		EndsAtUnixMs: int64(c.EndsAt), ItemId: c.ItemID, RequestId: c.RequestID, TargetEntityId: uint64(c.Target)}
}

// recallHotkey is the recall key's recall_kind (npc/recall_rules): its
// cooldown is SelfState.recall_ready_at_unix_ms.
const recallHotkey = "HOTKEY"

// RecallReadyAt is the recall key's cooldown expiry in e's cooldown table
// (SelfState.recall_ready_at_unix_ms), 0 when ready.
func RecallReadyAt(e *entity.Entity, hotkey string) int64 {
	if cd, ok := e.Combat.CooldownOf(entity.RecallCooldownPrefix + hotkey); ok {
		return int64(cd.ReadyAt)
	}
	return 0
}
