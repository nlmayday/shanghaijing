package main

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// equipsSent counts the ITEM_EQUIP commands in the outbox and returns the
// last one's request ID.
func equipsSent(s *session) (int, string) {
	n, rid := 0, ""
	for _, e := range sent(s) {
		if e.GetAssetCommand().GetOperation() == pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP {
			n, rid = n+1, e.GetRequestId()
		}
	}
	return n, rid
}

func combatState(in bool, leavesAtMs int64) *pb.Envelope {
	return tickWith(&pb.WorldEvent{Event: &pb.WorldEvent_SelfCombatState{SelfCombatState: &pb.SelfCombatState{
		InCombat: in, LeavesCombatAtUnixMs: leavesAtMs}}})
}

// Refused with WORLD_IN_COMBAT, the bot does not submit the equip again
// until the server says it left combat, then submits it once. The bot's
// own combat flag said "out of combat" all along (the stale case that
// used to resubmit every few seconds).
func TestEquipWaitsForLeavingCombatAfterRefusal(t *testing.T) {
	b, s := offlineCh1(t)
	b.c.items["w1"] = &pb.ItemInstanceView{InstanceId: "w1", TemplateId: "wpn", SlotId: "weapon", Location: pb.ItemLocation_ITEM_LOCATION_BAG}
	t0 := time.Unix(2001, 0)
	b.equip(t0)
	n, rid := equipsSent(s)
	if n != 1 {
		t.Fatalf("want the first ITEM_EQUIP, got %d", n)
	}
	b.c.replies = append(b.c.replies, ch1Reply{requestID: rid, op: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP.String(),
		code: pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT})
	b.handleReplies(t0.Add(100 * time.Millisecond))
	for d := time.Second; d <= 40*time.Second; d += 500 * time.Millisecond {
		b.equip(t0.Add(d))
		if n, _ := equipsSent(s); n != 0 {
			t.Fatalf("resubmitted ITEM_EQUIP %s after a WORLD_IN_COMBAT refusal, still in combat", d)
		}
	}
	s.handle(frame(2, combatState(true, 0)))
	b.equip(t0.Add(41 * time.Second))
	if n, _ := equipsSent(s); n != 0 {
		t.Fatal("still in combat: no ITEM_EQUIP")
	}
	s.handle(frame(3, combatState(false, 0)))
	b.equip(t0.Add(42 * time.Second))
	if n, _ := equipsSent(s); n != 1 {
		t.Fatalf("out of combat: want one ITEM_EQUIP, got %d", n)
	}
}
