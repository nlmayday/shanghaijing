// 地面掉落与拾取的显示规则（P2-C13；04_ux/02 §4.2 UI-HUD-004、§6.2；02_requirements/15 §6.4）。
// 只吃服务端给的事实：归属、保护到期与总到期都是绝对时刻，倒计时用注入的“现在”算；能不能拾取最后由服务端判定，
// 这里的判断只用来禁用按钮、写明原因、不发注定失败的请求。拾取结果以服务端为准：被别人先拾取时只提示“已被拾取”。
import type { QualityId } from "../../../ui/types";

export const LOOT_SCREEN = "UI-HUD-004";

/** 地面掉落的品类：装备与兽魂地面存续 120 秒、材料 60 秒（时长由服务端给到期时刻，客户端不写死）。 */
export const LOOT_CATEGORIES = ["equipment", "soul", "material"] as const;
export type LootCategory = (typeof LOOT_CATEGORIES)[number];

/** 品阶由低到高（DEC-2026-072 的品阶 ID）。 */
export const QUALITY_ORDER: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];

/** 归属：自己、别人、无归属。 */
export type LootOwner = "self" | "other" | "none";

export interface LootDrop {
  readonly dropId: string;
  /** 显示名（服务端或物品目录给出）。 */
  readonly name: string;
  readonly quality: QualityId;
  readonly category: LootCategory;
  readonly count: number;
  readonly bound: boolean;
  readonly owner: LootOwner;
  /** 归属保护到期的绝对时刻（毫秒）；没有保护为 null。 */
  readonly protectUntilMs: number | null;
  /** 专属掉落：保护到消失为止（不会转公开，如 ISS-331 教学武器），界面不写保护倒计时。 */
  readonly personal?: true;
  /** 地面总存续到期的绝对时刻（毫秒）。 */
  readonly expiresAtMs: number;
  /** 服务端标的高价值物（到期前强提示）。 */
  readonly highValue: boolean;
  /** 服务端标的风险魂（UI-HUD-004 必须状态）。 */
  readonly riskSoul: boolean;
  /** 强提示提前量（毫秒，服务端逐件下发的 expiry_warning_lead_ms）；没给时用配置。 */
  readonly warnLeadMs?: number;
}

export interface PickContext {
  readonly nowMs: number;
  readonly bagFull: boolean;
}

export type PickBlock = "protected" | "bag_full";
export type PickResult = "ok" | "taken" | "protected" | "bag_full" | "expired" | "pending";
export type PickFailure = Exclude<PickResult, "ok" | "taken">;

export type LootNotice =
  | { readonly dropId: string; readonly name: string; readonly kind: "taken" }
  | { readonly dropId: string; readonly name: string; readonly kind: "failed"; readonly reason: PickFailure };

export interface AutoPickRules {
  readonly enabled: boolean;
  readonly categories: readonly LootCategory[];
  readonly minQuality: QualityId;
}

const MS_PER_S = 1000;

export const qualityRank = (q: QualityId): number => QUALITY_ORDER.indexOf(q);

export function secondsLeft(atMs: number, nowMs: number): number {
  return Math.max(0, Math.ceil((atMs - nowMs) / MS_PER_S));
}

export const isExpired = (drop: LootDrop, nowMs: number): boolean => nowMs >= drop.expiresAtMs;

/** 归属保护剩余秒数；没有保护或已过保护为 0。 */
export function protectLeftS(drop: LootDrop, nowMs: number): number {
  return drop.protectUntilMs === null ? 0 : secondsLeft(drop.protectUntilMs, nowMs);
}

/** 此刻拾取会被什么挡住：他人保护中优先（清背包也拿不到），其次背包满。 */
export function pickBlock(drop: LootDrop, ctx: PickContext): PickBlock | null {
  if (drop.owner === "other" && protectLeftS(drop, ctx.nowMs) > 0) return "protected";
  return ctx.bagFull ? "bag_full" : null;
}

/** 列表里显示的掉落：去掉已到期的，按品阶由高到低、同品阶先到期的在前。 */
export function visibleDrops(drops: readonly LootDrop[], nowMs: number): readonly LootDrop[] {
  return drops
    .filter((d) => !isExpired(d, nowMs))
    .map((d, i) => ({ d, i }))
    .sort((a, b) => qualityRank(b.d.quality) - qualityRank(a.d.quality) || a.d.expiresAtMs - b.d.expiresAtMs || a.i - b.i)
    .map(({ d }) => d);
}

/** 全取：此刻能拾取且没有在途请求的条目。 */
export function pickAllTargets(drops: readonly LootDrop[], ctx: PickContext, pending: ReadonlySet<string>): readonly string[] {
  return visibleDrops(drops, ctx.nowMs)
    .filter((d) => !pending.has(d.dropId) && pickBlock(d, ctx) === null)
    .map((d) => d.dropId);
}

/** 高价值归属物到期前的强提示（§6.4）：提前量按服务端逐件下发的值，没给（或为 0）时用调用方按配置给的 fallbackMs。 */
export function isUrgent(drop: LootDrop, nowMs: number, fallbackMs: number): boolean {
  const left = drop.expiresAtMs - nowMs;
  const lead = drop.warnLeadMs !== undefined && drop.warnLeadMs > 0 ? drop.warnLeadMs : fallbackMs;
  return drop.owner === "self" && drop.highValue && left > 0 && left <= lead;
}

/** 拾取结果的提示：成功不在列表里提示（获得由背包与系统消息说明），被别人先拾取只说“已被拾取”。 */
export function noticeOf(drop: LootDrop, result: PickResult): LootNotice | null {
  if (result === "ok") return null;
  if (result === "taken") return { dropId: drop.dropId, name: drop.name, kind: "taken" };
  return { dropId: drop.dropId, name: drop.name, kind: "failed", reason: result };
}

/** 自动拾取：按设置的品类与最低品阶挑出要发拾取意图的条目；仍由服务端判定，在途的不重发。 */
export function autoPickTargets(drops: readonly LootDrop[], rules: AutoPickRules, ctx: PickContext, pending: ReadonlySet<string>): readonly string[] {
  if (!rules.enabled) return [];
  const min = qualityRank(rules.minQuality);
  return pickAllTargets(drops, ctx, pending).filter((id) => {
    const d = drops.find((x) => x.dropId === id);
    return d !== undefined && rules.categories.includes(d.category) && qualityRank(d.quality) >= min;
  });
}
