// 商店组件测试共用的示例视图（只给测试用，不进样张页）。物品名用 ASCII 占位，界面文案仍走文案表。
import type { BuybackEntry, SellItem, ShopBuybackView, ShopBuyView, ShopOffer, ShopSellView } from "./shop-model";

export const NOW = Date.UTC(2026, 11, 2, 12, 0);
const HOUR = 3_600_000;
const MINUTE = 60_000;

export const offer = (offerId: string, over: Partial<ShopOffer> = {}): ShopOffer => ({
  offerId,
  version: 1,
  currencyId: "spirit_stone",
  name: `offer-${offerId}`,
  quality: "fan",
  price: 10n,
  currency: "lingshi",
  bound: true,
  limit: { remaining: 30, total: 30, period: "daily", resetAtMs: NOW + 3 * HOUR + 20 * MINUTE },
  destination: "bag",
  maxQuantity: 30,
  maxReason: "limit",
  mergesIntoStack: false,
  ...over,
});

export const BUY: ShopBuyView = {
  offers: [offer("hp", { name: "hp-powder" }), offer("ref", { name: "sand", price: 25n, limit: { remaining: 2, total: 5, period: "daily", resetAtMs: NOW + HOUR }, maxQuantity: 2, destination: "stash" })],
  wallet: { lingshi: 1234n },
  priceChanged: false,
  undo: null,
};

export const sellItem = (instanceId: string, over: Partial<SellItem> = {}): SellItem => ({
  instanceId,
  name: `item-${instanceId}`,
  quality: "fan",
  count: 1,
  bound: false,
  locked: false,
  price: 1n,
  currency: "lingshi",
  block: null,
  ...over,
});

export const SELL: ShopSellView = {
  items: [
    sellItem("s1", { name: "iron-sword" }),
    sellItem("s2", { name: "bracer", quality: "ling", price: 2n }),
    sellItem("s3", { name: "bao-sword", quality: "bao", price: 2n }),
    sellItem("s4", { name: "locked-blade", locked: true }),
    sellItem("s5", { name: "hp-powder", block: "not_accepted", price: 0n }),
  ],
  buyback: { used: 3, capacity: 30, nearFull: false },
  selection: null,
};

/** 服务端对“当前所选”的预览结果（合计、将挤掉的回购条数）。 */
export const selection = (ids: readonly string[], evictCount = 0, total = 3n): NonNullable<ShopSellView["selection"]> => ({ ids, total, evictCount, sellable: true });

export const entry = (entryId: string, over: Partial<BuybackEntry> = {}): BuybackEntry => ({
  entryId,
  name: `entry-${entryId}`,
  quality: "fan",
  count: 1,
  price: 2n,
  currency: "lingshi",
  expiresAtMs: NOW + 23 * HOUR + 5 * MINUTE,
  block: null,
  ...over,
});

export const BUYBACK: ShopBuybackView = {
  entries: [entry("r1", { name: "iron-sword" }), entry("r2", { name: "bracer", block: "balance" }), entry("r3", { name: "sword", block: "capacity" })],
  usage: { used: 3, capacity: 30, nearFull: false },
};
