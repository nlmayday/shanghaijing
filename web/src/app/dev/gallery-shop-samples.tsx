import type { ReactNode } from "react";
import { rid } from "../../assets/manifest";
import { tsp } from "../../i18n/shop";
import { ShopWindow, type ShopWindowProps } from "../panels/shop/ShopWindow";
import type { ShopBuybackView, ShopBuyView, ShopSellView, ShopTab } from "../panels/shop/shop-model";
import type { SampleState } from "./gallery-samples";

// P2 界面骨架样张：NPC 商店（UI-SHOP-001 购买）与出售、回购（UI-SHOP-002）五种状态。数据是写死的示例，不连服务端；
// 价格、限购等数字只是示例，实际由服务端视图给出。图标用已登记的资源 ID（E 线交付的商店药品、符、装备、材料图标）。

const noop = (): void => undefined;
export const SHOP_SAMPLE_NOW = Date.UTC(2026, 11, 2, 12, 0);
const HOUR = 3_600_000;
const MINUTE = 60_000;
const daily = (remaining: number, total: number): { remaining: number; total: number; period: "daily"; resetAtMs: number } => ({ remaining, total, period: "daily", resetAtMs: SHOP_SAMPLE_NOW + 17 * HOUR + 40 * MINUTE });

export const SHOP_BUY: ShopBuyView = {
  offers: [
    { offerId: "SHOP-HP-01", version: 1, currencyId: "spirit_stone", name: tsp("loc.ui.shop.sample.hp"), quality: "fan", iconId: rid("EQP_SHOPHP01_DEFAULT_ICON_V001"), price: 10n, currency: "lingshi", bound: true, limit: daily(27, 30), destination: "bag", maxQuantity: 27, maxReason: "limit", mergesIntoStack: true },
    { offerId: "SHOP-MP-01", version: 1, currencyId: "spirit_stone", name: tsp("loc.ui.shop.sample.mp"), quality: "fan", iconId: rid("EQP_SHOPMP01_DEFAULT_ICON_V001"), price: 10n, currency: "lingshi", bound: true, limit: daily(30, 30), destination: "bag", maxQuantity: 30, maxReason: "limit", mergesIntoStack: false },
    { offerId: "SHOP-RETURN-01", version: 1, currencyId: "spirit_stone", name: tsp("loc.ui.shop.sample.return"), quality: "fan", iconId: rid("EQP_SHOPRETURN01_DEFAULT_ICON_V001"), price: 25n, currency: "lingshi", bound: true, limit: daily(10, 10), destination: "bag", maxQuantity: 6, maxReason: "balance", mergesIntoStack: false },
    { offerId: "SHOP-FLARE-01", version: 1, currencyId: "spirit_stone", name: tsp("loc.ui.shop.sample.flare"), quality: "fan", iconId: rid("EQP_SHOPFLARE01_DEFAULT_ICON_V001"), price: 15n, currency: "lingshi", bound: true, limit: daily(0, 10), destination: "bag", maxQuantity: 0, maxReason: "limit", mergesIntoStack: false },
    { offerId: "SHOP-REF-LQ", version: 1, currencyId: "spirit_stone", name: tsp("loc.ui.shop.sample.sand"), quality: "fan", iconId: rid("EQP_MATGENERIC_DEFAULT_ICON_V001"), price: 25n, currency: "lingshi", bound: true, limit: daily(5, 5), destination: "stash", maxQuantity: 5, maxReason: "limit", mergesIntoStack: false },
  ],
  wallet: { lingshi: 168n },
  priceChanged: false,
  undo: { orderId: "o-1", name: tsp("loc.ui.shop.sample.hp"), quantity: 3, refund: 30n, currency: "lingshi", expiresAtMs: SHOP_SAMPLE_NOW + 4 * MINUTE },
};

export const SHOP_SELL: ShopSellView = {
  items: [
    { instanceId: "s1", name: tsp("loc.ui.shop.sample.sword"), quality: "fan", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), count: 1, bound: false, locked: false, price: 1n, currency: "lingshi", block: null },
    { instanceId: "s2", name: tsp("loc.ui.shop.sample.bracer"), quality: "ling", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), count: 1, bound: false, locked: false, price: 2n, currency: "lingshi", block: null },
    { instanceId: "s3", name: tsp("loc.ui.shop.sample.bao_sword"), quality: "bao", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), count: 1, bound: false, locked: false, price: 2n, currency: "lingshi", block: null },
    { instanceId: "s4", name: tsp("loc.ui.shop.sample.sword"), quality: "fan", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), count: 1, bound: false, locked: true, price: 1n, currency: "lingshi", block: null },
    { instanceId: "s5", name: tsp("loc.ui.shop.sample.hp"), quality: "fan", iconId: rid("EQP_SHOPHP01_DEFAULT_ICON_V001"), count: 12, bound: true, locked: false, price: 0n, currency: "lingshi", block: "not_accepted" },
  ],
  buyback: { used: 27, capacity: 30, nearFull: true },
  selection: { ids: ["s1", "s2"], total: 3n, evictCount: 0, sellable: true },
};

export const SHOP_BUYBACK: ShopBuybackView = {
  entries: [
    { entryId: "r1", name: tsp("loc.ui.shop.sample.sword"), quality: "fan", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), count: 1, price: 1n, currency: "lingshi", expiresAtMs: SHOP_SAMPLE_NOW + 23 * HOUR + 12 * MINUTE, block: null },
    { entryId: "r2", name: tsp("loc.ui.shop.sample.bracer"), quality: "ling", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), count: 1, price: 2n, currency: "lingshi", expiresAtMs: SHOP_SAMPLE_NOW + 5 * HOUR, block: "capacity" },
    { entryId: "r3", name: tsp("loc.ui.shop.sample.sword"), quality: "fan", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), count: 1, price: 1n, currency: "lingshi", expiresAtMs: SHOP_SAMPLE_NOW + 40 * MINUTE, block: null },
  ],
  usage: { used: 3, capacity: 30, nearFull: false },
};

export const shopSampleProps = (tab: ShopTab): ShopWindowProps => ({
  phase: "ready",
  initialTab: tab,
  buy: SHOP_BUY,
  sell: SHOP_SELL,
  buyback: SHOP_BUYBACK,
  nowMs: SHOP_SAMPLE_NOW,
  submit: { state: "idle" },
  closedReason: null,
  initial: { x: 0, y: 0 },
  onClose: noop,
  onBuy: noop,
  onUndo: noop,
  onSell: noop,
  onBuyback: noop,
});

const EMPTY: Readonly<Record<ShopTab, Partial<ShopWindowProps>>> = {
  buy: { buy: { ...SHOP_BUY, offers: [], undo: null } },
  sell: { sell: { ...SHOP_SELL, items: [], buyback: { used: 0, capacity: 30, nearFull: false } } },
  buyback: { buyback: { entries: [], usage: { used: 0, capacity: 30, nearFull: false } } },
};

function sample(tab: ShopTab, state: SampleState): ReactNode {
  const common: ShopWindowProps = { ...shopSampleProps(tab), inline: true };
  switch (state) {
    case "loading":
      return <ShopWindow {...common} phase="loading" />;
    case "empty":
      return <ShopWindow {...common} {...EMPTY[tab]} />;
    case "error":
      return <ShopWindow {...common} phase="error" errorText={tsp("loc.ui.shop.sample.error")} onRetry={noop} />;
    case "disabled":
      // 购买页样张示范“进入战斗自动关闭”，出售页示范离开 NPC 距离，回购页示范服务端给的禁用原因。
      if (tab === "buy") return <ShopWindow {...common} closedReason="combat" />;
      if (tab === "sell") return <ShopWindow {...common} closedReason="distance" />;
      return <ShopWindow {...common} phase="disabled" disabledReason={tsp("loc.ui.shop.sample.disabled")} />;
    default:
      return <ShopWindow {...common} />;
  }
}

export const shopSample = (state: SampleState): ReactNode => sample("buy", state);
export const shopSellSample = (state: SampleState): ReactNode => sample("sell", state);
export const shopBuybackSample = (state: SampleState): ReactNode => sample("buyback", state);
