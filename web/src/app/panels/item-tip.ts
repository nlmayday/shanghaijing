// 物品提示数据（P2-C02 接线）：把资产视图里的装备实例与堆叠换成通用物品提示（ui/ItemHoverTip）的显示数据。
// 只搬运服务端给的值：装备属性与词条取 display_stats / affixes；对比只把两件的 display_stats 按属性 ID 逐项相减，不算任何公式。
// 标签（属性、词条、资质档、来源、品类、冷却组）走物品提示文案表；表里没有的服务端 ID 原样显示，不丢行。
import type { ItemInstanceView, StackView } from "../../gen/shj/v1/asset_pb";
import { Binding, SourceClass, StackCategory } from "../../gen/shj/v1/asset_types_pb";
import { hasCopy, lookupCopy } from "../../i18n";
import { ti, tiOptional } from "../../i18n/item-tip";
import type { CompareRow, ItemTip, QualityId, StackSell, StackUseEffect } from "../../ui";
import { itemDetailOf, statUnit, type ItemDetailCatalog } from "./item-detail";

/** 一项服务端属性（StatEntry）。 */
export interface StatValue {
  readonly statId: string;
  readonly value: bigint;
}

export const statLabel = (statId: string): string => tiOptional(`loc.ui.item_tip.stat.${statId.toLowerCase()}`) ?? statId;
const affixLabel = (affixId: string): string => tiOptional(`loc.ui.item_tip.affix.${affixId.toLowerCase()}`) ?? affixId;
const aptitudeText = (bandId: string): string => tiOptional(`loc.ui.item_tip.aptitude.${bandId.toLowerCase()}`) ?? bandId;
const sourceKey = (c: SourceClass): string => (SourceClass[c] ?? "UNSPECIFIED").toLowerCase();
const sourceText = (i: ItemInstanceView): string => tiOptional(`loc.ui.item_tip.source.${sourceKey(i.sourceClass)}`) ?? ti("loc.ui.item_tip.source.unspecified");

/** 候选减已穿戴，逐项按属性 ID 相减；只有一边有的属性按另一边为 0。顺序：候选的属性在前，已穿戴独有的在后。 */
export function compareRows(candidate: readonly StatValue[], equipped: readonly StatValue[]): CompareRow[] {
  const worn = new Map(equipped.map((s) => [s.statId, s.value]));
  const mine = new Set(candidate.map((s) => s.statId));
  const rows = candidate.map((s) => ({ statId: s.statId, delta: s.value - (worn.get(s.statId) ?? 0n) }));
  const onlyWorn = equipped.filter((s) => !mine.has(s.statId)).map((s) => ({ statId: s.statId, delta: -s.value }));
  return [...rows, ...onlyWorn].map((r) => ({ label: statLabel(r.statId), delta: Number(r.delta), unit: statUnit(r.statId) }));
}

/** 装备提示；给了同部位已穿戴的装备就带对比行。 */
export function instanceTipOf(i: ItemInstanceView, name: string, equipped: ItemInstanceView | null): ItemTip {
  const catalog: ItemDetailCatalog = { name: () => name, statLabel, affixLabel, tierText: (tier) => ti("loc.ui.item_tip.tier", { tier }), aptitudeText, sourceText };
  const detail = itemDetailOf(i, catalog);
  return equipped === null ? { kind: "equipment", detail } : { kind: "equipment", detail, compare: compareRows(i.displayStats, equipped.displayStats) };
}

const isBound = (b: Binding): boolean => b === Binding.CHARACTER || b === Binding.ACCOUNT;
const QUALITY_IDS: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];
const qualityOrNull = (id: string): QualityId | null => ((QUALITY_IDS as readonly string[]).includes(id) ? (id as QualityId) : null);
const CATEGORY_KEYS: Partial<Record<StackCategory, "material" | "consumable" | "quest_item">> = {
  [StackCategory.MATERIAL]: "material",
  [StackCategory.CONSUMABLE]: "consumable",
  [StackCategory.QUEST_ITEM]: "quest_item",
};
const categoryText = (c: StackCategory): string | undefined => {
  const key = CATEGORY_KEYS[c];
  return key === undefined ? undefined : ti(`loc.ui.item_tip.category.${key}`);
};
const cooldownGroupText = (group: string): string | undefined => (group === "" ? undefined : (tiOptional(`loc.ui.item_tip.cooldown_group.${group.toLowerCase()}`) ?? group));

/**
 * 堆叠提示：名称（调用方按 loc.item.<模板>.name 优先、name_key 兜底解析）、品阶、品类、数量、绑定、冷却组。
 * TODO(P2-C02，后端补 StackView 19–24 后接上)：stack_max → stackMax，sellable/sell_price → sellOf，description_key → descriptionText，
 * use_effect → useEffectOf，cooldown_ms → cooldownMs（0 不给）。生成代码里还没有这些字段，现在一律不给，界面不画那几行。
 */
export function stackTipOf(s: StackView, name: string): ItemTip {
  const category = categoryText(s.category);
  const group = cooldownGroupText(s.cooldownGroup);
  return {
    kind: "stack",
    detail: {
      name,
      quality: qualityOrNull(s.qualityId),
      ...(category === undefined ? {} : { categoryText: category }),
      amount: Number(s.amount),
      bound: isBound(s.binding),
      ...(group === undefined ? {} : { cooldownGroupText: group }),
    },
  };
}

/** 出售（StackView.sellable、sell_price，后端将补）：可出售带服务端单价，否则“不可出售”。 */
export const sellOf = (sellable: boolean, price: bigint): StackSell => (sellable ? { kind: "price", amount: price } : { kind: "not_sellable" });

/** 后端将补的 UseEffectSummary（StackView.use_effect）的形状；生成代码有了以后直接传生成的消息。 */
export interface UseEffectSummaryLike {
  readonly effectId: string;
  readonly summaryKey: string;
  readonly resourceId: string;
  readonly amountBpsPerTick: number;
  readonly durationMs: bigint;
  readonly tickMs: bigint;
}

/** 使用效果：资源名走文案表，数值原样带过去（显示时只换单位）；0 的时长与间隔不给。 */
export function useEffectOf(e: UseEffectSummaryLike | undefined): StackUseEffect | undefined {
  if (e === undefined) return undefined;
  const resource = e.resourceId === "" ? null : tiOptional(`loc.ui.item_tip.resource.${e.resourceId.toLowerCase()}`);
  const summary = e.summaryKey !== "" && hasCopy(e.summaryKey) ? lookupCopy(e.summaryKey) : null;
  return {
    ...(summary === null ? {} : { summaryText: summary }),
    ...(resource === null ? {} : { resourceText: resource }),
    ...(e.amountBpsPerTick > 0 ? { amountBpsPerTick: e.amountBpsPerTick } : {}),
    ...(e.durationMs > 0n ? { durationMs: Number(e.durationMs) } : {}),
    ...(e.tickMs > 0n ? { tickMs: Number(e.tickMs) } : {}),
  };
}
