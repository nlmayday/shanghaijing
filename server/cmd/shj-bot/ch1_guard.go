package main

import (
	"fmt"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Guards of the potion policy (test-tool values, 总指挥 2026-12-27): after
// a refused potion use the bag is re-read and the potion doubted for
// potionDoubtGap; the breaker turns potion-first off (the bot goes on with
// resting only) after breakerRefusals refusals in a row of one command and
// code, or more than breakerDeaths deaths within breakerDeathWindow.
const (
	potionDoubtGap     = 30 * time.Second
	breakerRefusals    = 5
	breakerDeaths      = 2
	breakerDeathWindow = time.Minute
	refuseLogGap       = time.Minute // between two logs of the same repeated refusal
)

// ch1Guard is the bot's guard state.
type ch1Guard struct {
	breaker     string    // why the breaker tripped; empty while not
	doubtUntil  time.Time // potions in the cache are not trusted before this
	refuseKey   string    // op and code of the current refusal streak
	refuseRun   int
	refuseLogAt time.Time
	deaths      []time.Time
}

// potionsTrusted: the breaker has not tripped and no refusal put the
// cached potions in doubt.
func (b *ch1Bot) potionsTrusted(now time.Time) bool {
	return b.g.breaker == "" && !now.Before(b.g.doubtUntil)
}

// refetchAssets asks for the bag and wallet views at once (not at the bag
// pace): after a refusal the server's view is the truth.
func (b *ch1Bot) refetchAssets(now time.Time) {
	b.viewAt = now
	b.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{
		Kinds: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS, pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}}}})
}

// doubtPotions follows a refused potion use or purchase: re-read the
// views and rest rather than drink until potionDoubtGap has passed.
func (b *ch1Bot) doubtPotions(now time.Time) {
	b.g.doubtUntil = now.Add(potionDoubtGap)
	b.refetchAssets(now)
}

// noteOutcome tracks the refusal streak of the bot's own asset commands;
// it reports whether a refusal should be logged (the first of a streak,
// then once per refuseLogGap).
func (b *ch1Bot) noteOutcome(op string, ok bool, code pb.ErrorCode, now time.Time) bool {
	if ok {
		if strings.HasPrefix(b.g.refuseKey, op+" ") {
			b.g.refuseKey, b.g.refuseRun = "", 0
		}
		return false
	}
	key := op + " " + codeName(code)
	if key != b.g.refuseKey {
		b.g.refuseKey, b.g.refuseRun = key, 0
	}
	b.g.refuseRun++
	switch {
	case b.g.refuseRun < breakerRefusals:
	case potionOp(op):
		b.trip(fmt.Sprintf("%s 连续被拒 %d 次", key, b.g.refuseRun), now)
	case b.g.refuseRun == breakerRefusals: // other commands have their own pacing; say it once per streak
		b.log.Error("同一命令连续被拒", "what", key, "times", b.g.refuseRun)
	}
	if b.g.refuseRun == 1 || now.Sub(b.g.refuseLogAt) >= refuseLogGap {
		b.g.refuseLogAt = now
		return true
	}
	return false
}

// potionOp: the commands of the potion policy (the breaker stops it).
func potionOp(op string) bool {
	return op == pb.AssetOperation_ASSET_OPERATION_ITEM_USE.String() || op == pb.AssetOperation_ASSET_OPERATION_SHOP_BUY.String()
}

// noteDeath trips the breaker on more than breakerDeaths deaths within
// breakerDeathWindow.
func (b *ch1Bot) noteDeath(at time.Time) {
	kept := b.g.deaths[:0]
	for _, d := range b.g.deaths {
		if at.Sub(d) < breakerDeathWindow {
			kept = append(kept, d)
		}
	}
	b.g.deaths = append(kept, at)
	if len(b.g.deaths) > breakerDeaths {
		b.trip(fmt.Sprintf("%s 内死亡 %d 次", breakerDeathWindow, len(b.g.deaths)), at)
	}
}

// trip stops the potion policy once: no more drinking or buying, resting
// only, and the reason goes to the log and the report.
func (b *ch1Bot) trip(why string, now time.Time) {
	if b.g.breaker != "" {
		return
	}
	b.g.breaker, b.potionFirst, b.shopping = why, false, false
	b.rec.breakerTripped(why)
	b.log.Error("熔断：停用药剂优先，退回纯休息继续跑", "why", why, "t", mmss(now.Sub(b.rec.start)))
}
