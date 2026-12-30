package main

import (
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// The "hunt and loot" script (shj-bot run -behavior loot, P2-D11 测试先行
// “刷怪捡装”): find a monster, fight it with the class's cast plan, pick up
// what it dropped; with a full bag walk to the camp, sell the 凡品 pieces
// and store the rest, then go back to hunting. A stall watch counts the
// times nothing changed for a whole window.

const behaviorLoot = "loot"

// Script tuning (test-tool values, not gameplay numbers).
const (
	lootAggroMm     = 30000            // monsters and drops this close are taken
	pickupRetry     = 3 * time.Second  // between two pickups of one drop
	pickupTries     = 3                // a drop is given up after this many refusals
	campRetryGap    = 5 * time.Minute  // after a camp visit that left the bag full
	campMaxCommands = 8                // asset commands per camp visit
	equipRetry      = 10 * time.Second // between two equips
	previewWait     = 5 * time.Second  // an unanswered sale preview is asked again
	saleBatch       = 5                // pieces per sale (the buyback list caps a sale)
)

// Script steps (part of the progress signature).
const (
	stepFarm = iota
	stepCamp
)

// thinker is what the run loop drives each think step.
type thinker interface {
	think(s *session, now time.Time)
	correct(s *session, now time.Time)
}

type lootBot struct {
	a      *actor
	watch  *stallWatch
	step   int
	target uint64
	// noCamp and noPickup switch parts off for the suites.
	noCamp, noPickup bool

	dropTries    map[string]int
	dropAt       map[string]time.Time
	campAt       time.Time // camp visits wait until then
	campCmds     int
	previewAt    time.Time
	equipAt      time.Time
	equipTried   map[string]bool
	campSold     bool // the sale of this visit is done (or refused)
	campLastRid  string
	campLastSale bool // the last camp command was a sale
	// noSale: the NPC refused a sale (ISS-407: test accounts' items are
	// test-marked); from then on the bot only deposits.
	noSale       bool
	campRefusals int
	debugAt      time.Time
	// killsPerHour caps engagements per hour since startedAt (the
	// standard player, ISS-399); 0 is no cap.
	killsPerHour int64
	startedAt    time.Time
	engaged      int
}

func newLootBot(a *actor, stallAfter time.Duration) *lootBot {
	return &lootBot{a: a, watch: newStallWatch(stallAfter), dropTries: map[string]int{}, dropAt: map[string]time.Time{},
		equipTried: map[string]bool{}}
}

func (b *lootBot) correct(s *session, now time.Time) { b.a.br.correct(s, now) }

func (b *lootBot) think(s *session, now time.Time) {
	b.watchStall(now)
	b.debug(now)
	s.assets.expire(now, assetAnswerTimeout, s.stats)
	if !s.st.alive() {
		b.target = 0
		b.a.br.think(s, now) // respawn handling
		return
	}
	if s.castLocked(now) {
		return
	}
	if b.a.fullSeen == 0 || b.a.wantViews {
		b.a.requestViews(now, b.a.wantViews)
		b.a.wantViews = false
	}
	if s.assets.pending() > 0 {
		return
	}
	b.a.fixLoadout(now)
	if b.equip(now) || b.camp(now) || b.pickup(now) || b.hunt(now) {
		return
	}
	b.a.br.think(s, now) // roam the spawn circles
}

func (b *lootBot) watchStall(now time.Time) {
	s := b.a.s
	var wallet int64
	if w, ok := b.a.c.wallets[b.a.d.stoneWallet]; ok {
		wallet = w.GetBalance()
	}
	sig := progressSignature(s.st.pos.X, s.st.pos.Y, b.target, len(b.a.c.items)+len(b.a.c.stacks), wallet, b.step)
	if !b.watch.observe(now, sig) {
		return
	}
	s.stats.count("stall")
	b.a.log.Warn("卡死", "account", s.acct.Name, "pos", ptM(s.st.pos), "step", b.step, "target", b.target,
		"bag", b.a.bagUsed(), "bag_cap", b.a.bagCap)
	b.a.br.mv.halt(s) // start over: drop the goal, the target and the visit
	b.target, b.step = 0, stepFarm
	b.campAt = now.Add(campRetryGap)
}

// equip wears a picked piece in a free slot (out of combat).
func (b *lootBot) equip(now time.Time) bool {
	it := b.a.wearable()
	if it == nil || b.equipTried[it.GetInstanceId()] || now.Sub(b.equipAt) < equipRetry || b.a.c.inCombatAt(b.a.s.serverNowMs()) {
		return false
	}
	b.equipAt = now
	b.equipTried[it.GetInstanceId()] = true
	b.a.s.sendAsset(equipCommand(it))
	return true
}

// pickup walks to the nearest drop the bot may take and picks it up.
func (b *lootBot) pickup(now time.Time) bool {
	if b.noPickup || b.a.bagFull() {
		return false
	}
	d := b.nearestDrop(now)
	if d == nil {
		return false
	}
	reach := max(b.a.c.pickupMm-pickupMarginMm, pickupMarginMm)
	if !b.a.goNear(toPt(d.GetPosition()), reach, now) || now.Sub(b.dropAt[d.GetDropId()]) < pickupRetry {
		return true
	}
	b.dropAt[d.GetDropId()] = now
	b.dropTries[d.GetDropId()]++
	b.a.s.sendPickup(d.GetDropId())
	return true
}

func (b *lootBot) nearestDrop(now time.Time) *pb.GroundDrop {
	nowMs := b.a.s.serverNowMs()
	var best *pb.GroundDrop
	for _, d := range b.a.c.drops {
		p := toPt(d.GetPosition())
		if !pickable(d, nowMs) || b.dropTries[d.GetDropId()] >= pickupTries || geom.Dist2(b.a.s.st.pos, p) > lootAggroMm*lootAggroMm {
			continue
		}
		if best == nil || geom.Dist2(b.a.s.st.pos, p) < geom.Dist2(b.a.s.st.pos, toPt(best.GetPosition())) {
			best = d
		}
	}
	return best
}

// hunt chases and fights the nearest living monster in range.
func (b *lootBot) hunt(now time.Time) bool {
	s := b.a.s
	id, ok := s.st.nearestMonsterExcept(b.a.e.lootless)
	if !ok || geom.Dist2(s.st.pos, s.st.entities[id].pos) > lootAggroMm*lootAggroMm {
		b.target = 0
		return false
	}
	if id != b.target {
		if !paceAllows(b.engaged, now.Sub(b.startedAt), b.killsPerHour) {
			b.rest()
			return true
		}
		b.engaged++
	}
	b.target = id
	reach := max(s.st.basicRange-attackMarginMm, 500)
	if b.a.goNear(s.st.entities[id].pos, reach, now) {
		b.a.attack(id, now)
	}
	return true
}

// camp runs a camp visit when the bag is full; true while visiting.
func (b *lootBot) camp(now time.Time) bool {
	if b.noCamp || b.a.d == nil {
		return false
	}
	if b.step == stepFarm {
		if !b.a.bagFull() || now.Before(b.campAt) {
			return false
		}
		b.step, b.campCmds, b.campSold, b.campRefusals, b.campLastRid = stepCamp, 0, false, 0, ""
		b.a.preview = nil
	}
	b.noteCampResult()
	if b.campCmds >= campMaxCommands || b.campRefusals > 1 {
		return b.leaveCamp(now)
	}
	ent, pos := b.a.npcAt(b.a.d.camp)
	if !b.a.goNear(pos, b.a.d.camp.reachMm, now) || ent == 0 {
		return true
	}
	if b.a.c.inCombatAt(b.a.s.serverNowMs()) {
		return b.fightBack(now)
	}
	plan := planCamp(b.a.c.items, b.a.c.stacks, b.a.d.lowQuality)
	if b.noSale {
		plan = plan.withoutSales()
	}
	if len(plan.sell) > 0 && !b.campSold {
		return b.sell(plan.sell[:min(len(plan.sell), saleBatch)], ent, now)
	}
	if len(plan.deposit) > 0 {
		b.campCmds++
		b.campLastSale = false
		b.campLastRid = b.a.s.sendAsset(depositCommand(pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, plan.deposit, ent)).GetRequestId()
		return true
	}
	return b.leaveCamp(now)
}

// noteCampResult counts a refused camp command (the server said no).
func (b *lootBot) noteCampResult() {
	if b.campLastRid == "" || len(b.a.results[b.campLastRid]) == 0 {
		return
	}
	r := b.a.results[b.campLastRid][0]
	switch {
	case r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS && b.campLastSale:
		b.refuseSales(codeName(r.GetErrorCode()))
	case r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS:
		b.campRefusals++
	default:
		b.campSold = false // sell the next batch, if any
	}
	delete(b.a.results, b.campLastRid)
	b.campLastRid = ""
}

// refuseSales records a refused sale by its code and turns the bot to
// deposit only for the rest of the run (ISS-407).
func (b *lootBot) refuseSales(code string) {
	b.a.s.stats.count("camp.sale_refused." + code)
	if !b.noSale && b.a.log != nil {
		b.a.log.Info("出售被拒，改为只存仓", "account", b.a.s.acct.Name, "code", code)
	}
	b.noSale = true
}

func (b *lootBot) leaveCamp(now time.Time) bool {
	b.step = stepFarm
	if b.a.bagFull() {
		b.campAt = now.Add(campRetryGap)
		b.a.s.stats.count("camp.left_full")
	}
	b.a.s.stats.count("camp.visit")
	return false
}

// sell asks for the sale preview, then sells at its total.
func (b *lootBot) sell(items []itemRef, npc uint64, now time.Time) bool {
	p := b.a.preview
	if p == nil {
		if now.Sub(b.previewAt) > previewWait {
			b.previewAt = now
			am, _, _ := amounts(items)
			b.a.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_ShopSellPreviewRequest{
				ShopSellPreviewRequest: &pb.ShopSellPreviewRequest{Items: am, NpcEntityId: npc}}})
		}
		return true
	}
	b.a.preview, b.campSold = nil, true
	if !p.GetSellable() {
		b.a.s.stats.count("camp.preview_unsellable")
		b.refuseSales(previewCode(p))
		return true
	}
	b.campCmds++
	b.campLastSale = true
	b.campLastRid = b.a.s.sendAsset(sellCommand(items, p.GetTotal(), p.GetEvictCount(), npc)).GetRequestId()
	return true
}

// fightBack answers whatever keeps the bot in combat at the camp.
func (b *lootBot) fightBack(now time.Time) bool {
	if v := b.a.s.st.entities[b.a.c.hitBy]; v != nil && v.alive && now.Sub(b.a.c.hitAt) < combatHitMemory {
		b.a.attack(b.a.c.hitBy, now)
	}
	return true
}

// rest idles until the pace allows the next kill; resting is progress
// for the stall watch.
func (b *lootBot) rest() {
	b.target = 0
	b.a.br.mv.halt(b.a.s)
	b.watch.seen = false
	b.a.s.stats.count("pace.rest")
}

// debug logs the script's state every half minute (-v).
func (b *lootBot) debug(now time.Time) {
	if now.Before(b.debugAt) {
		return
	}
	b.debugAt = now.Add(30 * time.Second)
	b.a.log.Debug("loot", "account", b.a.s.acct.Name, "step", b.step, "target", b.target, "drops", len(b.a.c.drops),
		"bag", b.a.bagUsed(), "bag_cap", b.a.bagCap, "views", b.a.fullSeen, "pending", b.a.s.assets.pending(), "pos", ptM(b.a.s.st.pos))
}
