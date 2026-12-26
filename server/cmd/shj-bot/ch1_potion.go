package main

import (
	"fmt"
	"sort"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// Potion policy (test-tool values, not gameplay numbers; the first two are
// the defaults of -potion-below-pct and -potion-stock): drink an HP potion
// below potionBelowPct when the consumable cooldown allows, and while
// grinding top the bag up to potionStock at the map's potion shop once
// fewer than potionRestockAt are left and the wallet affords one.
const (
	potionBelowPct  = 50
	potionStock     = 5
	potionRestockAt = 2
	shopRetryGap    = 10 * time.Minute // after the shop refused or had nothing to sell
	drinkRetryGap   = 2 * time.Second  // after a refused use
	shopNoteGap     = time.Minute      // between two logs of the same reason not to shop
	spiritStone     = "SPIRIT_STONE"   // eco/currencies currency_id: the code npc/offers.currency names
	cooldownGroupKy = "group:"         // CooldownSync key prefix of an item cooldown group
	recoverHP       = "RECOVER_HP"     // item_templates.use_kind of HP potions
)

// ch1PotionShop is where the bot buys HP potions: the NPC, its shop
// service, the offer and the potion template it sells.
type ch1PotionShop struct {
	npc, shopID, offerID, template string
	// wallet is the wallet key of the offer's currency: the server keys
	// wallets (WalletView.currency_id) by the eco/currencies row id
	// (spirit_stone), not by the currency_id column offers name.
	wallet    string
	reachMm   int64
	basePrice int64 // only to judge whether to walk there; the price paid is the shop view's
}

// bindPotionData reads the HP potion templates (item/item_templates) and
// the lowest-tier HP potion offer of a shop whose NPC stands on this map
// (npc/offers, npc/npcs, npc/shops), paid from the wallet eco/currencies
// keys that currency under.
func bindPotionData(d *ch1Data, rows func(string) []gamedata.Row, m *mapdata.Map) {
	d.hpPotions = map[string]int{}
	for _, r := range rows("item/item_templates") {
		if str(r.Data["use_kind"]) != recoverHP {
			continue
		}
		tier, _ := toInt(r.Data["realm_tier"])
		d.hpPotions[str(r.Data["template_id"])] = int(tier)
		d.potionGroup = cooldownGroupKy + str(r.Data["cooldown_group"])
	}
	shopNPC := map[string]string{}
	for _, r := range rows("npc/npcs") {
		if str(r.Data["map_id"]) == m.ID() {
			for _, s := range strs(r.Data["service_ids"]) {
				shopNPC[s] = str(r.Data["npc_id"])
			}
		}
	}
	walletKey := ""
	for _, r := range rows("eco/currencies") {
		if str(r.Data["currency_id"]) == spiritStone {
			walletKey = str(r.Data["id"])
		}
	}
	if walletKey == "" {
		return
	}
	var offers []gamedata.Row
	for _, r := range rows("npc/offers") {
		_, potion := d.hpPotions[str(r.Data["item_id"])]
		if potion && shopNPC[str(r.Data["shop_id"])] != "" && str(r.Data["currency"]) == spiritStone {
			offers = append(offers, r)
		}
	}
	if len(offers) == 0 {
		return
	}
	sort.Slice(offers, func(i, j int) bool {
		ti, tj := d.hpPotions[str(offers[i].Data["item_id"])], d.hpPotions[str(offers[j].Data["item_id"])]
		if ti != tj {
			return ti < tj
		}
		return str(offers[i].Data["offer_id"]) < str(offers[j].Data["offer_id"])
	})
	o := offers[0]
	price, _ := toInt(o.Data["base_price"])
	p := &ch1PotionShop{npc: shopNPC[str(o.Data["shop_id"])], shopID: str(o.Data["shop_id"]), offerID: str(o.Data["offer_id"]),
		template: str(o.Data["item_id"]), wallet: walletKey, basePrice: price, reachMm: talkMarginMm}
	for _, r := range rows("npc/shops") {
		if str(r.Data["service_id"]) == p.shopID {
			if v, ok := toInt(r.Data["distance"]); ok {
				p.reachMm = max(v*mmPerM-talkMarginMm, talkMarginMm)
			}
		}
	}
	d.potion = p
}

// shouldDrink: below the share, a potion in the bag, the cooldown group
// ready and no use in flight.
func shouldDrink(hp, hpMax, belowPct int64, have bool, readyAtMs, nowMs int64, pending bool) bool {
	return hpMax > 0 && hp*100 < hpMax*belowPct && have && readyAtMs <= nowMs && !pending
}

// drinkThreshold is the HP share below which the bot drinks: with
// potion-first it drinks up to the rest threshold too, so a potion is
// taken before the bot ever starts resting.
func drinkThreshold(potionBelow, restBelow int64, first bool) int64 {
	if first {
		return max(potionBelow, restBelow)
	}
	return potionBelow
}

// potionHandlesLow reports that a potion deals with low HP, so the bot
// should not start resting: potion-first is on and a potion is in the bag
// with its cooldown ready (or a use is already in flight).
func potionHandlesLow(first, have bool, readyAtMs, nowMs int64, pending bool) bool {
	return first && have && (pending || readyAtMs <= nowMs)
}

// buyQuantity tops have up to stock within the server's cap and what the
// wallet affords at unit.
func buyQuantity(have, stock int64, maxQty uint32, wallet, unit int64) int64 {
	if unit <= 0 {
		return 0
	}
	return max(0, min(stock-have, int64(maxQty), wallet/unit))
}

// potionStack is the bag stack to drink from (lowest tier, then stack ID)
// and the number of HP potions in the bag.
func (c *ch1State) potionStack(templates map[string]int) (*pb.StackView, int64) {
	var best *pb.StackView
	var n int64
	for _, s := range c.stacks {
		tier, ok := templates[s.GetTemplateId()]
		if !ok || s.GetLocation() != pb.ItemLocation_ITEM_LOCATION_BAG || s.GetAmount() <= 0 {
			continue
		}
		n += s.GetAmount()
		if s.GetPendingRequestId() != "" {
			continue
		}
		if best == nil || tier < templates[best.GetTemplateId()] ||
			(tier == templates[best.GetTemplateId()] && s.GetStackId() < best.GetStackId()) {
			best = s
		}
	}
	return best, n
}

// wallet is the spendable balance of wallet key id, when a wallet view
// with it was seen.
func (c *ch1State) wallet(id string) (int64, bool) {
	w, ok := c.wallets[id]
	if !ok {
		return 0, false
	}
	return w.GetBalance() - w.GetReserved(), true
}

// drinkPotion uses an HP potion when shouldDrink says so.
func (b *ch1Bot) drinkPotion(now time.Time) {
	if len(b.d.hpPotions) == 0 || now.Before(b.drinkRetry) {
		return
	}
	st, _ := b.c.potionStack(b.d.hpPotions)
	if !shouldDrink(b.s.st.hp, b.c.hpMax, drinkThreshold(b.potionBelow, b.restBelow, b.potionFirst), st != nil, b.s.st.readyAt[b.d.potionGroup], b.s.serverNowMs(), b.assetBusy(now)) {
		return
	}
	ac := &pb.AssetCommand{RequestId: requestID(), Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE,
		TargetIds:        []string{st.GetStackId()},
		ExpectedVersions: []*pb.ExpectedVersion{{TargetId: st.GetStackId(), Version: st.GetVersion()}},
		ConfigHashSeen:   b.s.configHash, ClientBuild: b.s.cfg.build,
		Body: &pb.AssetCommand_ItemUse{ItemUse: &pb.ItemUse{ItemId: st.GetStackId(), Amount: 1}}}
	b.pendingAsset[ac.GetRequestId()] = menuCmd{op: ac.GetOperation(), quest: st.GetTemplateId()}
	b.pendingAt = now
	b.s.c.send(&pb.Envelope{RequestId: ac.GetRequestId(), Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}})
	b.log.Info("喝药", "template", st.GetTemplateId(), "hp", b.s.st.hp, "hp_max", b.c.hpMax)
}

// restock buys potions at the map's potion shop between fights; true
// while it is busy doing so (walking there, waiting for the shop). Every
// reason not to go is logged (paced by skipShop).
func (b *ch1Bot) restock(now time.Time) bool {
	if now.Before(b.shopRetryAt) {
		return false // giveUpShop logged why
	}
	_, have := b.c.potionStack(b.d.hpPotions)
	if have >= b.potionStock || (!b.shopping && have >= potionRestockAt) {
		b.shopping = false
		return false
	}
	p := b.d.potion
	if p == nil {
		b.skipShop(now, "no_shop", "本图没有卖回血药的药铺")
		return false
	}
	if b.c.inCombatAt(b.s.serverNowMs()) {
		b.skipShop(now, "in_combat", fmt.Sprintf("战斗中，脱战后再去药铺（剩 %d 瓶）", have))
		return false
	}
	wallet, ok := b.c.wallet(p.wallet)
	if !ok {
		b.skipShop(now, "wallet_unknown", "钱包未知：没收到 "+p.wallet+" 的钱包视图，已请求")
		b.requestWallet(now)
		return false
	}
	if wallet < p.basePrice {
		b.shopping = false
		b.skipShop(now, "too_poor", fmt.Sprintf("灵石不够：可用 %d，一瓶 %d", wallet, p.basePrice))
		return false
	}
	b.shopping = true
	if b.assetBusy(now) {
		return true
	}
	ent := b.c.npcEntity[p.npc]
	pos, known := b.d.npcPos[p.npc]
	if v := b.s.st.entities[ent]; ent != 0 && v != nil {
		pos, known = v.pos, true
	}
	if !known {
		b.giveUpShop(now, "不知道药铺 NPC 位置 "+p.npc)
		return false
	}
	if !b.goNear(pos, p.reachMm, now) || ent == 0 {
		return true
	}
	return b.shopStep(ent, have, wallet, now)
}

// shopStep opens the shop, then buys from the view it answered with.
func (b *ch1Bot) shopStep(ent uint64, have, wallet int64, now time.Time) bool {
	p := b.d.potion
	if b.c.shop == nil || b.c.shop.GetShopId() != p.shopID {
		if now.Sub(b.menuAt) >= requestGap {
			b.menuAt = now
			b.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_ShopViewRequest{ShopViewRequest: &pb.ShopViewRequest{ShopId: p.shopID, NpcEntityId: ent}}})
		}
		return true
	}
	view := b.c.shop
	b.c.shop = nil // a fresh view before the next purchase
	var offer *pb.ShopOffer
	for _, o := range view.GetOffers() {
		if o.GetOfferId() == p.offerID {
			offer = o
		}
	}
	if offer == nil || !offer.GetAvailable() || view.GetPurchaseBlockedReason() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		b.giveUpShop(now, "药铺不卖："+codeName(view.GetPurchaseBlockedReason())+" "+codeName(offer.GetUnavailableErrorCode()))
		return false
	}
	qty := buyQuantity(have, b.potionStock, offer.GetMaxQuantity(), wallet, offer.GetUnitPrice())
	if qty <= 0 {
		b.giveUpShop(now, "药铺买不了：上限或灵石不够")
		return false
	}
	ac := &pb.AssetCommand{RequestId: requestID(), Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY,
		ConfigHashSeen: b.s.configHash, ClientBuild: b.s.cfg.build,
		Body: &pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{ShopId: p.shopID, OfferId: p.offerID, OfferVersion: offer.GetOfferVersion(),
			Quantity: qty, ExpectedPrice: qty * offer.GetUnitPrice(), CurrencyId: offer.GetCurrencyId(), NpcEntityId: ent}}}
	b.pendingAsset[ac.GetRequestId()] = menuCmd{op: ac.GetOperation(), quest: p.template, qty: qty, cost: qty * offer.GetUnitPrice()}
	b.pendingAt = now
	b.s.c.send(&pb.Envelope{RequestId: ac.GetRequestId(), Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}})
	b.log.Info("买药", "template", p.template, "qty", qty, "price", qty*offer.GetUnitPrice(), "wallet", wallet)
	return true
}

func (b *ch1Bot) giveUpShop(now time.Time, why string) {
	b.shopping, b.shopRetryAt = false, now.Add(shopRetryGap)
	b.lastErr = why
	b.rec.shopSkipped(why)
	b.log.Info("暂不买药", "why", why, "retry_in", shopRetryGap.String())
}

// skipShop logs why restock did not go shopping this step: at once when
// the reason (key) changes, else at most once per shopNoteGap.
func (b *ch1Bot) skipShop(now time.Time, key, why string) {
	b.rec.shopSkipped(why)
	if key == b.shopSkip && now.Sub(b.shopSkipAt) < shopNoteGap {
		return
	}
	b.shopSkip, b.shopSkipAt = key, now
	b.log.Info("暂不买药", "why", why)
}

// requestWallet asks for the wallet and bag views (at the bag view pace).
func (b *ch1Bot) requestWallet(now time.Time) {
	if now.Sub(b.viewAt) <= viewGap {
		return
	}
	b.viewAt = now
	b.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{
		Kinds: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS, pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}}}})
}

// potionReply counts a finished potion use or purchase.
func (b *ch1Bot) potionReply(cmd menuCmd, ok bool, now time.Time) {
	switch cmd.op {
	case pb.AssetOperation_ASSET_OPERATION_ITEM_USE:
		if ok {
			b.rec.potionUsed()
		} else {
			b.drinkRetry = now.Add(drinkRetryGap)
		}
	case pb.AssetOperation_ASSET_OPERATION_SHOP_BUY:
		if ok {
			b.rec.potionBought(cmd.qty, cmd.cost)
			b.log.Info("买药成功", "qty", cmd.qty, "cost", cmd.cost)
		} else {
			b.rec.potionBuyRefused()
			b.giveUpShop(now, "买药被拒")
		}
	}
}
