package main

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The "out of combat" SelfCombatState can reach the bot before the
// WORLD_IN_COMBAT refusal of an equip (2026-12-28 side-quest run: stuck 14
// minutes at the tutorial equip). Waiting only for a later exit then waits
// forever; when the server's last word is already "out of combat", the
// equip is resubmitted after a short pause.
func TestEquipWaitEndsWhenAlreadyOutOfCombat(t *testing.T) {
	b, _ := offlineCh1(t)
	b.c.inCombat = false
	now := time.Unix(3000, 0)
	b.equipReplyAt(menuCmd{op: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, quest: "eq"}, pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT, now)
	if !b.waitingToEquip(now) {
		t.Fatal("resubmitted at once; want a short pause first")
	}
	if b.waitingToEquip(now.Add(equipRetryAfter + time.Millisecond)) {
		t.Fatal("still waiting although the server already said out of combat")
	}
}

// While the server still says "in combat", the bot keeps waiting for the
// exit (总指挥 2026-12-27: no resubmission in combat).
func TestEquipWaitHoldsWhileInCombat(t *testing.T) {
	b, _ := offlineCh1(t)
	b.c.inCombat, b.c.leavesAt = true, 0
	now := time.Unix(3000, 0)
	b.equipReplyAt(menuCmd{op: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, quest: "eq"}, pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT, now)
	if !b.waitingToEquip(now.Add(time.Minute)) {
		t.Fatal("resubmitted while the server still says in combat")
	}
}
