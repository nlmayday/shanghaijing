package main

import (
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// equipReply starts waiting for the end of combat when the server refused
// an equip with WORLD_IN_COMBAT (总指挥 2026-12-27: no resubmission until
// the bot is out of combat).
func (b *ch1Bot) equipReply(cmd menuCmd, code pb.ErrorCode) {
	if cmd.op != pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP || code != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
		return
	}
	if !b.equipWait {
		b.log.Info("穿戴：战斗中被拒，等脱战再换", "template", cmd.quest)
	}
	b.equipWait, b.equipWaitMark = true, b.c.combatExits
}

// waitingToEquip is true while an equip waits for the server's "out of
// combat" (a SelfCombatState with in_combat false after the refusal); it
// settles the combat meanwhile, as before an equip.
func (b *ch1Bot) waitingToEquip(now time.Time) bool {
	if !b.equipWait {
		return false
	}
	if b.c.combatExits > b.equipWaitMark {
		b.equipWait = false
		b.log.Info("穿戴：已脱战，补发")
		return false
	}
	if b.c.inCombatAt(b.s.serverNowMs()) {
		b.settleCombat(now)
	}
	return true
}
