package main

import (
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// equipRetryAfter is how long after a WORLD_IN_COMBAT refusal the bot
// resubmits when the server's last combat state already says "out" but no
// new exit came: long enough not to resend every few seconds on a stale
// flag (总指挥 2026-12-27), short enough not to stall the run (2026-12-28:
// stuck 14 minutes when the exit arrived before the refusal).
const equipRetryAfter = time.Minute

// equipReplyAt starts waiting for the end of combat when the server refused
// an equip with WORLD_IN_COMBAT at now (总指挥 2026-12-27: no resubmission
// until the bot is out of combat).
func (b *ch1Bot) equipReplyAt(cmd menuCmd, code pb.ErrorCode, now time.Time) {
	if cmd.op != pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP || code != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
		return
	}
	if !b.equipWait {
		b.log.Info("穿戴：战斗中被拒，等脱战再换", "template", cmd.quest)
	}
	b.equipWait, b.equipWaitMark, b.equipWaitAt = true, b.c.combatExits, now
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
	// The "out" may have arrived before the refusal (counted before the
	// mark): the server's last word is already out of combat.
	if !b.c.inCombat && now.Sub(b.equipWaitAt) > equipRetryAfter {
		b.equipWait = false
		b.log.Info("穿戴：服务端已是脱战状态，补发")
		return false
	}
	if b.c.inCombatAt(b.s.serverNowMs()) {
		b.settleCombat(now)
	}
	return true
}
