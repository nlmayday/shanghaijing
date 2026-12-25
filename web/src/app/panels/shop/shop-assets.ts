// 商店视图映射（P2-C07，S07 asset_views.proto）：把服务端的商店视图、出售预览与资产视图换成商店窗口的视图模型。
// 只搬运服务端给的值：单价、限购、重置时刻、数量上限与原因、出售单价与阻止原因、回购价与期限都不在客户端算。
// 唯一的整数运算是协议约定的：限购剩余 = purchase_limit − purchased（asset_views.proto）。
import { create } from "@bufbuild/protobuf";
import { ShopAccess, ShopViewSchema, QuantityCapReason, type ShopOffer as PbOffer, type ShopPurchaseRecord, type ShopView } from "../../../gen/shj/v1/asset_views_pb";
import { SellBlockReason, type BuybackEntry as PbBuybackEntry, type ItemInstanceView, type ShopSellLine, type ShopSellPreview, type StackView } from "../../../gen/shj/v1/asset_pb";
import { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { tsp } from "../../../i18n/shop";
import type { ItemRef } from "../../../state/asset/inventory-commands";
import { containerEntries, isLoaded, type AssetState } from "../../../state/asset/view";
import { AssetViewKind } from "../../../gen/shj/v1/asset_pb";
import { iconOf, isBound, qualityOf, type BagCatalog } from "../bag/bag-assets";
import { instanceTipOf, stackTipOf } from "../item-tip";
import type { ItemTip } from "../../../ui";
import type { BuybackEntry, CurrencyId, MaxReason, PurchaseUndo, SellItem, SellSelection, SellServerBlock, ShopBuybackView, ShopBuyView, ShopOffer, ShopSellView } from "./shop-model";

/** NPC 商店只收这个币种（02_requirements/24 §3）；其他币种的商品不进商店页。 */
export const SHOP_CURRENCY_ID = "spirit_stone";
const CURRENCY_OF: Readonly<Record<string, CurrencyId>> = { [SHOP_CURRENCY_ID]: "lingshi" };

const REASONS: Readonly<Record<QuantityCapReason, MaxReason>> = {
  [QuantityCapReason.UNSPECIFIED]: "none",
  [QuantityCapReason.NONE]: "none",
  [QuantityCapReason.BAG_SPACE]: "capacity",
  [QuantityCapReason.WALLET]: "balance",
  [QuantityCapReason.LIMIT_REMAINING]: "limit",
  [QuantityCapReason.STOCK]: "stock",
};

const SELL_BLOCKS: Readonly<Partial<Record<SellBlockReason, SellServerBlock>>> = {
  [SellBlockReason.QUEST_ITEM]: "quest",
  [SellBlockReason.TEST_MARKED]: "test_marked",
  [SellBlockReason.EQUIPPED]: "equipped",
  [SellBlockReason.PENDING]: "pending",
  [SellBlockReason.NOT_BUYABLE]: "not_accepted",
};


/** 商品现在买不了的短原因：还没下单，不能用命令失败文案（“没有扣款、物品没有变化”）。 */
const UNAVAILABLE: Partial<Record<ErrorCode, "limit" | "stock" | "wallet" | "bag" | "offer_gone" | "combat" | "dead" | "channeling" | "busy" | "pending">> = {
  [ErrorCode.SHOP_LIMIT_REACHED]: "limit",
  [ErrorCode.SHOP_STOCK_EXHAUSTED]: "stock",
  [ErrorCode.WALLET_INSUFFICIENT]: "wallet",
  [ErrorCode.BAG_FULL]: "bag",
  [ErrorCode.SHOP_OFFER_NOT_FOUND]: "offer_gone",
  // ShopView.purchase_blocked_reason：打开时按商店服务的状态要求判定的快照（总指挥 2026-12-14）。
  [ErrorCode.WORLD_IN_COMBAT]: "combat",
  [ErrorCode.WORLD_ENTITY_DEAD]: "dead",
  [ErrorCode.WORLD_CHANNELING]: "channeling",
  [ErrorCode.WORLD_BUSY]: "busy",
  [ErrorCode.ASSET_PENDING]: "pending",
};
const unavailableText = (code: ErrorCode): string => tsp(`loc.ui.shop.unavailable.${UNAVAILABLE[code] ?? "other"}`);

/** 整个商店现在买不了（战斗中、死亡等）时，每件商品照列、按该原因置灰；面板开着时状态变化不推送，购买仍由服务端判。 */
function blockedOffer(offer: ShopOffer, blocked: ErrorCode): ShopOffer {
  if (blocked === ErrorCode.UNSPECIFIED) return offer;
  return { ...offer, maxQuantity: 0, unavailableText: unavailableText(blocked) };
}

/** 商品提示：商品还不是实例，按堆叠的样子显示名称、品阶、绑定（没有数量）。 */
function offerTip(o: PbOffer, name: string): ItemTip {
  const quality = qualityOf(o.qualityId);
  return { kind: "stack", detail: { name, quality: o.qualityId === "" ? null : quality, bound: isBound(o.binding) } };
}

const withTip = (tip: ItemTip | undefined): { readonly tip?: ItemTip } => (tip === undefined ? {} : { tip });

/** 实例或堆叠的提示（出售列表、回购列表）。 */
function tipOf(inst: ItemInstanceView | undefined, stack: StackView | undefined, name: string): ItemTip | undefined {
  if (inst !== undefined) return instanceTipOf(inst, name, null);
  return stack === undefined ? undefined : stackTipOf(stack, name);
}

function offerOf(o: PbOffer, catalog: BagCatalog): ShopOffer | null {
  const currency = CURRENCY_OF[o.currencyId];
  if (currency === undefined) return null;
  const limit =
    o.purchaseLimit === undefined
      ? null
      : { remaining: Math.max(0, o.purchaseLimit - o.purchased), total: o.purchaseLimit, period: "daily" as const, resetAtMs: Number(o.resetAtUnixMs) };
  const name = catalog.name(o.nameKey);
  return {
    offerId: o.offerId,
    version: o.offerVersion,
    name,
    tip: offerTip(o, name),
    quality: qualityOf(o.qualityId),
    price: o.unitPrice,
    currency,
    currencyId: o.currencyId,
    bound: isBound(o.binding),
    limit,
    // 数量上限已含背包空间，买到的一定放得进背包；服务端没有单独的去向字段。
    destination: "bag",
    maxQuantity: o.available ? o.maxQuantity : 0,
    maxReason: REASONS[o.maxQuantityReason] ?? "none",
    mergesIntoStack: o.mergesIntoStack,
    ...iconOf(o.iconAssetId),
    ...(o.available ? {} : { unavailableText: unavailableText(o.unavailableErrorCode) }),
  };
}

/** 服务端判定可撤销的最近一笔购买；没有时为 null。 */
function undoOf(view: ShopView, offers: readonly ShopOffer[], catalog: BagCatalog): PurchaseUndo | null {
  const latest = [...view.recentPurchases].filter((r: ShopPurchaseRecord) => r.undoable).sort((a, b) => Number(b.purchasedAtUnixMs - a.purchasedAtUnixMs))[0];
  const currency = latest === undefined ? undefined : CURRENCY_OF[latest.currencyId];
  if (latest === undefined || currency === undefined) return null;
  const known = view.offers.find((o) => o.offerId === latest.offerId);
  return {
    orderId: latest.purchaseRequestId,
    name: known === undefined ? latest.offerId : (offers.find((o) => o.offerId === known.offerId)?.name ?? catalog.name(known.nameKey)),
    quantity: Number(latest.quantity),
    refund: latest.totalPrice,
    currency,
    expiresAtMs: Number(latest.undoUntilUnixMs),
  };
}

/** 钱包还没取到时为 null（窗口显示加载中，不显示 0）。 */
export function shopBuyViewFrom(view: ShopView, assets: AssetState, catalog: BagCatalog, priceChanged: boolean): ShopBuyView | null {
  if (!isLoaded(assets, AssetViewKind.WALLETS)) return null;
  const offers = view.offers.flatMap((o) => {
    const offer = offerOf(o, catalog);
    return offer === null ? [] : [blockedOffer(offer, view.purchaseBlockedReason)];
  });
  const balance = assets.wallets.get(SHOP_CURRENCY_ID)?.balance ?? 0n;
  return { offers, wallet: { lingshi: balance }, priceChanged, undo: undoOf(view, offers, catalog) };
}

/** 背包里可以拿去出售的物品（整堆或整件）。 */
export function sellCandidates(assets: AssetState): ItemRef[] {
  return containerEntries(assets, ContainerKind.BAG).flatMap((e) => {
    if (e.instance !== null) return [{ itemId: e.itemId, amount: 1n, version: e.instance.version }];
    return e.stack === null ? [] : [{ itemId: e.itemId, amount: e.stack.amount, version: e.stack.version }];
  });
}

function sellItemOf(ref: ItemRef, assets: AssetState, catalog: BagCatalog, line: ShopSellLine | undefined): SellItem {
  const inst = assets.items.get(ref.itemId);
  const stack = assets.stacks.get(ref.itemId);
  const common = { price: line?.subtotal ?? 0n, currency: "lingshi" as const, block: SELL_BLOCKS[line?.blockReason ?? SellBlockReason.UNSPECIFIED] ?? null };
  const lockedByServer = line?.blockReason === SellBlockReason.LOCKED;
  if (inst !== undefined) {
    const name = catalog.name(inst.nameKey);
    return { instanceId: ref.itemId, name, quality: qualityOf(inst.qualityId), count: 1, bound: isBound(inst.binding), locked: inst.locked || lockedByServer, ...iconOf(inst.iconAssetId), ...common, ...withTip(tipOf(inst, undefined, name)) };
  }
  const name = stack === undefined ? ref.itemId : catalog.name(stack.nameKey);
  return {
    instanceId: ref.itemId,
    name,
    ...iconOf(stack?.iconAssetId ?? ""),
    ...withTip(tipOf(undefined, stack, name)),
    quality: stack === undefined ? "fan" : qualityOf(stack.qualityId),
    count: Number(ref.amount),
    bound: stack === undefined ? false : isBound(stack.binding),
    locked: lockedByServer,
    ...common,
  };
}

/** 出售页：列表与单价取整个背包的出售预览；还没回来为 null（加载中）。 */
export function shopSellViewFrom(view: ShopView, assets: AssetState, catalog: BagCatalog, list: ShopSellPreview | null, selection: SellSelection | null): ShopSellView | null {
  if (list === null) return null;
  const lines = new Map(list.lines.map((l) => [l.itemId, l]));
  const items = sellCandidates(assets).map((ref) => sellItemOf(ref, assets, catalog, lines.get(ref.itemId)));
  return { items, buyback: usageOf(view), selection };
}

/** 回购用量：条数与上限取服务端；“将满”＝已经满了（再卖就会挤掉最早的），不另设阈值。 */
function usageOf(view: ShopView): { used: number; capacity: number; nearFull: boolean } {
  const used = view.buyback?.count ?? 0;
  const capacity = view.buyback?.limit ?? 0;
  return { used, capacity, nearFull: capacity > 0 && used >= capacity };
}

function buybackEntryOf(e: PbBuybackEntry, view: ShopView, catalog: BagCatalog): BuybackEntry | null {
  const currency = CURRENCY_OF[e.currencyId];
  if (currency === undefined) return null;
  const inst = view.buybackItems.find((i) => i.instanceId === e.itemId);
  const stack = view.buybackStacks.find((s) => s.stackId === e.itemId);
  const nameKey = inst?.nameKey ?? stack?.nameKey ?? "";
  const name = nameKey === "" ? e.itemId : catalog.name(nameKey);
  return {
    entryId: e.buybackEntryId,
    name,
    ...iconOf(inst?.iconAssetId ?? stack?.iconAssetId ?? ""),
    ...withTip(tipOf(inst, stack, name)),
    quality: qualityOf(inst?.qualityId ?? stack?.qualityId ?? ""),
    count: stack === undefined ? 1 : Number(stack.amount),
    price: e.price,
    currency,
    expiresAtMs: Number(e.expiresAtUnixMs),
    block: null,
  };
}

/** 只有出售回购、没有商店的 NPC：用资产视图里的回购列表与托管物品拼一份不带商品的商店视图，出售与回购页照常用。 */
export function buybackOnlyShopView(assets: AssetState, npcEntityId: bigint): ShopView {
  const ids = new Set((assets.buyback?.entries ?? []).map((e) => e.itemId));
  return create(ShopViewSchema, {
    npcEntityId,
    access: ShopAccess.OK,
    ...(assets.buyback === null ? {} : { buyback: assets.buyback }),
    buybackItems: [...assets.items.values()].filter((i) => ids.has(i.instanceId)),
    buybackStacks: [...assets.stacks.values()].filter((s) => ids.has(s.stackId)),
  });
}

export function shopBuybackViewFrom(view: ShopView, catalog: BagCatalog): ShopBuybackView {
  const entries = (view.buyback?.entries ?? []).flatMap((e) => buybackEntryOf(e, view, catalog) ?? []);
  return { entries, usage: usageOf(view) };
}

/** 商店整体能否使用：服务端说不能时给出禁用原因文案键。 */
export function accessBlockOf(access: ShopAccess): "unavailable" | "restricted" | null {
  if (access === ShopAccess.NPC_UNAVAILABLE) return "unavailable";
  return access === ShopAccess.RED_NAME_DENIED || access === ShopAccess.GRAY_NAME_LIMITED ? "restricted" : null;
}
