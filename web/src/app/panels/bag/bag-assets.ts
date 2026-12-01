// 背包视图由资产状态层填充（P2-C01 接线，UI-BAG-001）：只搬运服务端视图里的字段，不计算任何资产数值。
// 协议没给的显示信息（配置文案、堆叠的品阶与品类）由调用方的目录给出，见 BagCatalog。
import { Binding, ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import type { ItemInstanceView, StackView } from "../../../gen/shj/v1/asset_pb";
import { containerEntries, containerOf, type AssetState, type ContainerEntry } from "../../../state/asset/view";
import type { QualityId } from "../../../ui";
import type { BagCategory, BagItem, BagView } from "./bag-model";

const QUALITY_IDS: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];

/**
 * 视图里没有、要从别处得到的显示信息：
 * - name：配置文案键（name_key）→ 显示名；
 * - stackCategory / stackQuality：StackView 不带品类与品阶（缺口已报总指挥），由物品模板目录给出。
 */
export interface BagCatalog {
  readonly name: (nameKey: string) => string;
  readonly stackCategory: (templateId: string) => Exclude<BagCategory, "equipment">;
  readonly stackQuality: (templateId: string) => QualityId;
}

const isQuality = (id: string): id is QualityId => (QUALITY_IDS as readonly string[]).includes(id);
const isBound = (b: Binding): boolean => b === Binding.CHARACTER || b === Binding.ACCOUNT;

function fromInstance(i: ItemInstanceView, catalog: BagCatalog, pending: boolean): BagItem {
  return { instanceId: i.instanceId, name: catalog.name(i.nameKey), quality: isQuality(i.qualityId) ? i.qualityId : "fan", category: "equipment", count: 1, bound: isBound(i.binding), locked: i.locked, pending };
}

function fromStack(s: StackView, catalog: BagCatalog, pending: boolean): BagItem {
  return { instanceId: s.stackId, name: catalog.name(s.nameKey), quality: catalog.stackQuality(s.templateId), category: catalog.stackCategory(s.templateId), count: Number(s.amount), bound: isBound(s.binding), locked: false, pending };
}

function toItem(e: ContainerEntry, catalog: BagCatalog, isBusy: (id: string) => boolean): BagItem | null {
  const pending = isBusy(e.itemId);
  if (e.instance !== null) return fromInstance(e.instance, catalog, pending);
  if (e.stack !== null) return fromStack(e.stack, catalog, pending);
  return null;
}

/** 一个容器（背包、仓库）的视图；还没有该容器的快照时为 null（窗口显示加载中）。容量来源与扩容节点协议未给，留空不显示。 */
export function containerViewFromAssets(assets: AssetState, kind: ContainerKind, catalog: BagCatalog, isBusy: (id: string) => boolean): BagView | null {
  const c = containerOf(assets, kind);
  if (c === null) return null;
  const items = containerEntries(assets, kind)
    .map((e) => toItem(e, catalog, isBusy))
    .filter((i): i is BagItem => i !== null);
  return { capacity: { used: c.slots.length, total: c.capacity, sources: [] }, items };
}

export const bagViewFromAssets = (assets: AssetState, catalog: BagCatalog, isBusy: (id: string) => boolean): BagView | null => containerViewFromAssets(assets, ContainerKind.BAG, catalog, isBusy);
