// 商店外壳的视图模型（P2 界面骨架，UI-SHOP-001 商店、UI-SHOP-002 出售与回购；02_requirements/24 §3、§8、§9，02_requirements/15 §8）。
// 价格、货币、持有量、限购、重置时间、数量上限、回购价与期限都由服务端视图给出，客户端不算价格（AGENTS.md §4）。
// 购买、撤销、出售、回购只报告意图；命令（request_id、offer_version、expected_price）与等待由 ConnectedShopWindow 接资产会话。
// 金额都是服务端给的整数，用 bigint 保存（asset_views.proto 的 int64），不用浮点。
import type { ResourceId } from "../../../assets/manifest";
import type { ItemTip, QualityId } from "../../../ui";

export type ShopTab = "buy" | "sell" | "buyback";
export const SHOP_TABS: readonly ShopTab[] = ["buy", "sell", "buyback"];

export const SHOP_SCREEN: Readonly<Record<ShopTab, string>> = {
  buy: "UI-SHOP-001",
  sell: "UI-SHOP-002",
  buyback: "UI-SHOP-002",
};

/** NPC 商店只收灵石（02_requirements/24 §3）；以后有别的货币时由服务端视图带出。 */
export type CurrencyId = "lingshi";

/** 数量上限取的是哪一项（服务端算好 min(库存, 限购, 余额, 背包容量) 后告诉界面）。 */
export type MaxReason = "none" | "limit" | "balance" | "capacity" | "stock";

/** 购买后去向：背包，或背包放不下时进入奖励暂存（以服务端结算为准）。 */
export type Destination = "bag" | "stash";

export interface PurchaseLimit {
  readonly remaining: number;
  readonly total: number;
  readonly period: "daily" | "weekly";
  /** 下次重置的绝对时间戳（毫秒），不存剩余秒数。 */
  readonly resetAtMs: number;
}

export interface ShopOffer {
  readonly offerId: string;
  /** 商品版本：服务端价格变了版本就变，旧版本的确认框随之作废。 */
  readonly version: number;
  readonly name: string;
  readonly quality: QualityId;
  readonly iconId?: ResourceId;
  /** 悬停提示（服务端视图换成的显示数据，P2-C02 接线）。 */
  readonly tip?: ItemTip;
  /** 单价（整数金额）。 */
  readonly price: bigint;
  readonly currency: CurrencyId;
  /** 服务端的币种 ID（购买命令带上）。 */
  readonly currencyId: string;
  readonly bound: boolean;
  readonly limit: PurchaseLimit | null;
  readonly destination: Destination;
  /** 本次最多能买几份（服务端给出）；0 表示现在买不了。 */
  readonly maxQuantity: number;
  readonly maxReason: MaxReason;
  /** 服务端预判购买后会与已有堆叠合并（合并后不能快捷撤销，02_requirements/24 §8.1）。 */
  readonly mergesIntoStack: boolean;
  /** 服务端标出现在不能买时，原因的显示文字（取自服务端原因码）；有它时代替数量上限原因。 */
  readonly unavailableText?: string;
}

/** 可撤销的上一笔误购（服务端判定可撤销时才给）。 */
export interface PurchaseUndo {
  readonly orderId: string;
  readonly name: string;
  readonly quantity: number;
  readonly refund: bigint;
  readonly currency: CurrencyId;
  readonly expiresAtMs: number;
  /** 上一次撤销被拒或失败时服务端给的原因文字（显示在撤销条下面）。 */
  readonly errorText?: string;
}

export interface ShopBuyView {
  readonly offers: readonly ShopOffer[];
  readonly wallet: Readonly<Record<CurrencyId, bigint>>;
  /** 服务端刚拒绝了旧价购买（价格版本不符）：列表已是新价，只提示，不自动重试。 */
  readonly priceChanged: boolean;
  readonly undo: PurchaseUndo | null;
}

/** 服务端给出的不能出售原因（NPC 不收购、任务物等，02_requirements/24 §7）。 */
export type SellServerBlock = "not_accepted" | "quest" | "test_marked" | "equipped" | "pending";
export type SellBlock = "locked" | SellServerBlock | "high_value";

export interface SellItem {
  readonly instanceId: string;
  readonly name: string;
  readonly quality: QualityId;
  readonly iconId?: ResourceId;
  /** 悬停提示（服务端视图换成的显示数据，P2-C02 接线）。 */
  readonly tip?: ItemTip;
  readonly count: number;
  readonly bound: boolean;
  readonly locked: boolean;
  /** 这件（整堆）的出售所得（整数，服务端给出）。 */
  readonly price: bigint;
  readonly currency: CurrencyId;
  readonly block: SellServerBlock | null;
}

export interface BuybackUsage {
  readonly used: number;
  readonly capacity: number;
  /** 服务端判定列表将满。 */
  readonly nearFull: boolean;
}

/** 服务端对“当前所选”的出售预览：合计与将挤掉的最早回购条数（DEC-2026-155）都由服务端给，客户端不算。 */
export interface SellSelection {
  /** 这份预览对应的所选实例。 */
  readonly ids: readonly string[];
  readonly total: bigint;
  readonly evictCount: number;
  readonly sellable: boolean;
}

export interface ShopSellView {
  readonly items: readonly SellItem[];
  readonly buyback: BuybackUsage;
  /** 当前所选的服务端预览；还没回来为 null（出售按钮等它，不放行）。 */
  readonly selection: SellSelection | null;
  /** 当前所选的预览请求失败的原因（服务端错误码的文案）；有它时不再显示“正在核对”，给“重试”。 */
  readonly previewError?: string;
}

export type BuybackBlock = "balance" | "capacity";

export interface BuybackEntry {
  readonly entryId: string;
  readonly name: string;
  readonly quality: QualityId;
  readonly iconId?: ResourceId;
  /** 悬停提示（服务端视图换成的显示数据，P2-C02 接线）。 */
  readonly tip?: ItemTip;
  readonly count: number;
  /** 回购价 = 原出售所得（服务端给出）。 */
  readonly price: bigint;
  readonly currency: CurrencyId;
  readonly expiresAtMs: number;
  readonly block: BuybackBlock | null;
}

export interface ShopBuybackView {
  readonly entries: readonly BuybackEntry[];
  readonly usage: BuybackUsage;
}

/** 页面自动关闭的原因（04_ux/02 §3：进入战斗时商店这类资产页自动关闭；离开 NPC 距离同样关闭）。 */
export type ShopClosedReason = "combat" | "distance";

/** 当前这笔命令的状态（由调用方按服务端结果给出）：querying 只能查询原请求，不能重新提交。 */
export type ShopSubmit = { readonly state: "idle" | "pending" | "querying" | "success" } | { readonly state: "error"; readonly errorText: string };

/** 高价值保护：宝品及以上不进批量出售（02_requirements/15 §8 与批量分解同一保护）。 */
export const isHighValue = (q: QualityId): boolean => q !== "fan" && q !== "ling";

/** 不能勾选出售的原因：锁定优先，其次服务端原因，再次高价值保护。 */
export function sellBlockOf(item: SellItem): SellBlock | null {
  if (item.locked) return "locked";
  if (item.block !== null) return item.block;
  return isHighValue(item.quality) ? "high_value" : null;
}

/** 批量出售的默认选择：未锁定、可出售的凡品与灵品。 */
export const defaultSellSelection = (items: readonly SellItem[]): readonly string[] => items.filter((i) => sellBlockOf(i) === null).map((i) => i.instanceId);

const MS_PER_MINUTE = 60_000;
const MINUTES_PER_HOUR = 60;

export interface Remaining {
  readonly hours: number;
  readonly minutes: number;
}

/** 距绝对时间戳还剩多久，向上取到分钟；已到期为 null。 */
export function remainingTime(untilMs: number, nowMs: number): Remaining | null {
  if (untilMs <= nowMs) return null;
  const total = Math.ceil((untilMs - nowMs) / MS_PER_MINUTE);
  return { hours: Math.floor(total / MINUTES_PER_HOUR), minutes: total % MINUTES_PER_HOUR };
}

export const undoVisible = (undo: PurchaseUndo | null, nowMs: number): undo is PurchaseUndo => undo !== null && undo.expiresAtMs > nowMs;

/** 两组实例 ID 是否是同一批（不看顺序）。 */
export function sameIds(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((id) => b.includes(id));
}
