// 背包视图由资产状态层填充（P2-C01 接线，UI-BAG-001）：只搬运服务端视图里的字段，不计算任何资产数值。
// 协议没给的显示信息（配置文案、堆叠的品阶与品类）由调用方的目录给出，见 BagCatalog。
// 这是不带物品提示的核心：世界包（快捷栏、聊天）只引这里；提示的生成（item-tip）由调用方传入，窗口经 bag-assets.ts 带上（世界包减重，2026-12-26）。
import { Binding, CapacitySourceKind, ContainerKind, ExpansionKind, ItemClass, ItemLocation, StackCategory } from "../../../gen/shj/v1/asset_types_pb";
import type { ContainerView, ItemInstanceView, StackView } from "../../../gen/shj/v1/asset_pb";
import { containerEntries, containerOf, type AssetState, type ContainerEntry } from "../../../state/asset/view";
import type { ItemTip, QualityId } from "../../../ui";
import { t } from "../../../i18n";
import { isResourceId, type ResourceId } from "../../../assets/manifest";
import type { BagCapacity, BagCategory, BagItem, BagView, CapacitySource, NextExpansion } from "./bag-model";

const QUALITY_IDS: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];

/**
 * 视图里没有、要从别处得到的显示信息：name 是配置文案键（name_key）→ 显示名。
 * 品阶与品类已由服务端视图给出（StackView.quality_id、category，ItemInstanceView.item_class，S07b）。
 */
export interface BagCatalog {
  readonly name: (nameKey: string) => string;
}

/** 物品提示的生成（item-tip.ts 的两个函数）；不给时格子不带提示。 */
export interface ItemTips {
  readonly instance: (i: ItemInstanceView, name: string, equipped: ItemInstanceView | null) => ItemTip;
  readonly stack: (s: StackView, name: string) => ItemTip;
}

const isQuality = (id: string): id is QualityId => (QUALITY_IDS as readonly string[]).includes(id);
export const qualityOf = (id: string): QualityId => (isQuality(id) ? id : "fan");
/** 背包格用：拿不到品阶时为 null，不画品阶色框（总指挥 2026-12-08）。 */
const knownQuality = (id: string): QualityId | null => (isQuality(id) ? id : null);

/** 名称：name_key 为空或目录里没有（目录回退成原键）时用“未鉴定物品”，不显示模板 ID 或原键。 */
function nameOf(nameKey: string, catalog: BagCatalog): { readonly name: string; readonly unnamed?: true } {
  const name = nameKey === "" ? "" : catalog.name(nameKey);
  return name === "" || name === nameKey ? { name: t("loc.ui.item.unnamed_name"), unnamed: true } : { name };
}
/** 装备与兽魂实例的名字键：服务端没下发 name_key 时按模板 ID 拼（配置 display_name_key 一律是 loc.item.<模板>.name）。 */
export const instanceNameKey = (i: Pick<ItemInstanceView, "nameKey" | "templateId">): string => (i.nameKey !== "" ? i.nameKey : i.templateId === "" ? "" : `loc.item.${i.templateId}.name`);

export const isBound = (b: Binding): boolean => b === Binding.CHARACTER || b === Binding.ACCOUNT;

/** 堆叠品类：不认识的值（含任务物品误入）按材料显示（asset_types.proto 的约定）。 */
const stackCategoryOf = (c: StackCategory): Exclude<BagCategory, "equipment" | "soul"> => (c === StackCategory.CONSUMABLE ? "consumable" : "material");

/** 服务端给的图标资源 ID（后端 302d198c，取模板原值）；空或格式不对时不给，格子画占位字。 */
export const iconOf = (raw: string): { readonly iconId?: ResourceId } => (isResourceId(raw) ? { iconId: raw } : {});

/** 同部位已穿戴的装备（对比用）；兽魂、已穿戴的、没有部位的不对比。 */
function wornFor(i: ItemInstanceView, assets: AssetState): ItemInstanceView | null {
  if (i.itemClass === ItemClass.BEAST_SOUL || i.slotId === "" || i.location === ItemLocation.EQUIPPED) return null;
  const worn = containerEntries(assets, ContainerKind.EQUIPPED).find((e) => e.instance !== null && e.instance.instanceId !== i.instanceId && e.instance.slotId === i.slotId);
  return worn?.instance ?? null;
}

function fromInstance(i: ItemInstanceView, slot: number, catalog: BagCatalog, pending: boolean, assets: AssetState, tips: ItemTips | undefined): BagItem {
  const category: BagCategory = i.itemClass === ItemClass.BEAST_SOUL ? "soul" : "equipment";
  const named = nameOf(instanceNameKey(i), catalog);
  return { instanceId: i.instanceId, slot, ...named, quality: knownQuality(i.qualityId), category, count: 1, bound: isBound(i.binding), locked: i.locked, pending, ...iconOf(i.iconAssetId), ...(tips === undefined ? {} : { tip: tips.instance(i, named.name, wornFor(i, assets)) }) };
}

/** 提示里的堆叠名：先按模板 ID 查物品文案（loc.item.<模板>.name），查不到用格子上的名字（name_key 或兜底名）。 */
function stackTipName(s: StackView, catalog: BagCatalog, fallback: string): string {
  const key = s.templateId === "" ? "" : `loc.item.${s.templateId}.name`;
  const byTemplate = key === "" ? "" : catalog.name(key);
  return byTemplate !== "" && byTemplate !== key ? byTemplate : fallback;
}

function fromStack(s: StackView, slot: number, catalog: BagCatalog, pending: boolean, tips: ItemTips | undefined): BagItem {
  const named = nameOf(s.nameKey, catalog);
  return { instanceId: s.stackId, slot, ...named, quality: knownQuality(s.qualityId), category: stackCategoryOf(s.category), ...(s.templateId !== "" ? { templateId: s.templateId } : {}), count: Number(s.amount), bound: isBound(s.binding), locked: s.locked, ...(s.realmTier > 0 ? { tier: s.realmTier } : {}), ...(s.cooldownGroup !== "" ? { cooldownGroup: s.cooldownGroup } : {}), ...(s.cooldownMs > 0n ? { cooldownMs: Number(s.cooldownMs) } : {}), pending, ...iconOf(s.iconAssetId), ...(tips === undefined ? {} : { tip: tips.stack(s, stackTipName(s, catalog, named.name)) }) };
}

function toItem(e: ContainerEntry, catalog: BagCatalog, isBusy: (id: string) => boolean, assets: AssetState, tips: ItemTips | undefined): BagItem | null {
  const pending = isBusy(e.itemId);
  if (e.instance !== null) return fromInstance(e.instance, e.slot, catalog, pending, assets, tips);
  if (e.stack !== null) return fromStack(e.stack, e.slot, catalog, pending, tips);
  return null;
}

const SOURCE_KINDS: Partial<Record<CapacitySourceKind, CapacitySource["kind"]>> = {
  [CapacitySourceKind.BASE]: "base",
  [CapacitySourceKind.REALM_BREAKTHROUGH]: "realm",
  [CapacitySourceKind.PAID_CONVENIENCE]: "paid",
};

function sourcesOf(c: ContainerView): CapacitySource[] {
  return c.capacitySources.flatMap((s) => {
    const kind = SOURCE_KINDS[s.kind];
    return kind === undefined ? [] : [{ kind, slots: s.slots }];
  });
}

function expansionOf(c: ContainerView): NextExpansion | undefined {
  const n = c.nextExpansion;
  if (n === undefined) return undefined;
  if (n.kind === ExpansionKind.REALM_BREAKTHROUGH) return { kind: "realm", node: n.node, bonusSlots: n.bonusSlots };
  if (n.kind === ExpansionKind.PAID_CONVENIENCE) return { kind: "paid", node: 0, bonusSlots: n.bonusSlots };
  return undefined;
}

/** 容量显示：来源、下一次扩容、总上限都取服务端字段，不在客户端相加或推算；服务端没给来源（旧视图）时不显示来源与扩容。 */
function capacityOf(c: ContainerView): BagCapacity {
  const base: BagCapacity = { used: c.slots.length, total: c.capacity, sources: sourcesOf(c) };
  if (base.sources.length === 0) return base;
  const next = expansionOf(c);
  return {
    ...base,
    nextFreeExpandNode: next?.kind === "realm" ? next.node : null,
    ...(next === undefined ? {} : { nextExpansion: next }),
    ...(c.capacityLimit > 0 ? { limit: c.capacityLimit } : {}),
  };
}

/** 一个容器（背包、仓库）的视图；还没有该容器的快照时为 null（窗口显示加载中）。 */
export function containerViewFromAssets(assets: AssetState, kind: ContainerKind, catalog: BagCatalog, isBusy: (id: string) => boolean, tips?: ItemTips): BagView | null {
  const c = containerOf(assets, kind);
  if (c === null) return null;
  const items = containerEntries(assets, kind)
    .map((e) => toItem(e, catalog, isBusy, assets, tips))
    .filter((i): i is BagItem => i !== null);
  return { capacity: capacityOf(c), items };
}

export const bagViewFromAssets = (assets: AssetState, catalog: BagCatalog, isBusy: (id: string) => boolean, tips?: ItemTips): BagView | null => containerViewFromAssets(assets, ContainerKind.BAG, catalog, isBusy, tips);
