// 背包外壳的视图模型（P2 界面骨架，UI-BAG-001）。字段是界面要显示的东西，全部由服务端资产视图给出；
// P2-C01 资产状态层落地后由它填充，这里不做任何资产写入。筛选只改显示，不改实例位置（02_requirements/15 §6.2）。
import type { ResourceId } from "../../../assets/manifest";
import type { ItemTip, QualityId } from "../../../ui";

/** 普通背包格里的品类（任务物品在独立容器，货币在钱包，都不占格：02_requirements/15 §6.1）。 */
export type BagCategory = "equipment" | "soul" | "material" | "consumable";
export const BAG_CATEGORIES: readonly BagCategory[] = ["equipment", "soul", "material", "consumable"];

export interface BagItem {
  readonly instanceId: string;
  /** 服务端格位号；给了就按格位摆放（空格能当拖放落点），没给按顺序紧凑排。 */
  readonly slot?: number;
  readonly name: string;
  /** null：服务端还没给品阶（模板数据未录入），不画品阶色框。 */
  readonly quality: QualityId | null;
  /** 名称拿不到、显示“未鉴定物品”兜底名（总指挥 2026-12-08）。 */
  readonly unnamed?: boolean;
  /** 阶数（StackView.realm_tier、ItemInstanceView.realm_tier，0 即无阶时不给）。 */
  readonly tier?: number;
  /** 穿戴所需境界节点（ItemInstanceView.required_realm_node，ISS-357）；非装备或 0 时不给。 */
  readonly requiredNode?: number;
  readonly category: BagCategory;
  /** 堆叠的模板 ID（快捷栏按模板认物品）；装备与兽魂实例不给。 */
  readonly templateId?: string;
  readonly count: number;
  readonly bound: boolean;
  readonly locked: boolean;
  /** 服务端标为待处理（有进行中的命令）：显示待处理角标，不能发起其他操作。 */
  readonly pending?: boolean;
  /** 本次登录以来新进背包、还没看过（客户端本地判定，总指挥 2026-12-02）。 */
  readonly isNew?: boolean;
  /** 物品图标的资源 ID（由物品模板配置给出）；没有时只显示品阶框。 */
  readonly iconId?: ResourceId;
  /** 冷却组（StackView.cooldown_group，如 CONSUMABLE）；没有冷却组不给。 */
  readonly cooldownGroup?: string;
  /** 冷却时长（毫秒，服务端视图 StackView.cooldown_ms）；快捷栏用掉后先按它显示预测冷却。没有冷却不给。 */
  readonly cooldownMs?: number;
  /** 冷却中：剩余与总时长（毫秒），按冷却列表里 "group:" + 冷却组的服务端到期时刻算。 */
  readonly cooldown?: { readonly leftMs: number; readonly totalMs: number };
  /** 悬停与选中时显示的物品提示（服务端视图换成的显示数据，P2-C02 接线）；没有时不出提示。 */
  readonly tip?: ItemTip;
}

/** 容量来源：基础、境界突破赠送、付费便利扩展（DEC-2026-024）。数值由服务端给出。 */
export interface CapacitySource {
  readonly kind: "base" | "realm" | "paid";
  readonly slots: number;
}

/** 下一次扩容（服务端给出）：境界突破加格，或付费便利扩展（bonusSlots 为还能买的格数）。 */
export interface NextExpansion {
  readonly kind: "realm" | "paid";
  /** 境界节点；付费为 0。 */
  readonly node: number;
  readonly bonusSlots: number;
}

export interface BagCapacity {
  readonly used: number;
  readonly total: number;
  readonly sources: readonly CapacitySource[];
  /** 下一次免费扩容的境界节点；没有后续突破节点时为 null；服务端视图还没给出时不填（不显示这一项）。 */
  readonly nextFreeExpandNode?: number | null;
  /** 服务端给的下一次扩容（含付费）；没有时不填。 */
  readonly nextExpansion?: NextExpansion;
  /** 容量总上限（含付费）；服务端给 0 表示不适用，这里不填。 */
  readonly limit?: number;
}

export interface BagView {
  readonly capacity: BagCapacity;
  /** 按服务端位置排好的物品。 */
  readonly items: readonly BagItem[];
}

export interface BagFilter {
  readonly category: BagCategory | "all";
  readonly search: string;
  /** 品阶（P2-C03）；不给或 "all" 不筛。 */
  readonly quality?: QualityId | "all";
  /** 阶数（BagItem.tier）；不给或 "all" 不筛。 */
  readonly tier?: number | "all";
  /** 等级：穿戴所需境界节点（BagItem.requiredNode，ISS-357）；不给或 "all" 不筛。 */
  readonly level?: number | "all";
  /** 只看能穿的：所需节点不高于当前节点（ISS-357）。 */
  readonly wearableOnly?: boolean;
  /** 绑定：只看绑定、只看未绑定；不给或 "all" 不筛。 */
  readonly bound?: "all" | "bound" | "unbound";
}

export const NO_FILTER: BagFilter = { category: "all", search: "", quality: "all", tier: "all", level: "all", wearableOnly: false, bound: "all" };

const on = <T,>(v: T | "all" | undefined): v is T => v !== undefined && v !== "all";

export const isFiltering = (f: BagFilter): boolean => f.category !== "all" || f.search.trim() !== "" || on(f.quality) || on(f.tier) || on(f.level) || f.wearableOnly === true || on(f.bound);

/** 能穿：带所需节点且不高于当前节点（门派限制仍由服务端判）。 */
const wearable = (i: BagItem, selfNode: number): boolean => i.requiredNode !== undefined && i.requiredNode <= selfNode;

/** selfNode：自己当前的境界节点，只给“只看能穿的”用；不知道时按 0（什么都穿不了）。 */
export function filterBag<T extends BagItem>(items: readonly T[], f: BagFilter, selfNode = 0): readonly T[] {
  const text = f.search.trim();
  return items.filter(
    (i) =>
      (f.category === "all" || i.category === f.category) &&
      (text === "" || i.name.includes(text)) &&
      (!on(f.quality) || i.quality === f.quality) &&
      (!on(f.tier) || i.tier === f.tier) &&
      (!on(f.level) || i.requiredNode === f.level) &&
      (f.wearableOnly !== true || wearable(i, selfNode)) &&
      (!on(f.bound) || i.bound === (f.bound === "bound")),
  );
}

/** 阶数筛选的选项：背包里实际有的阶，从小到大。 */
export function tiersOf(items: readonly BagItem[]): number[] {
  return [...new Set(items.flatMap((i) => (i.tier === undefined ? [] : [i.tier])))].sort((a, b) => a - b);
}

export const isFull = (c: BagCapacity): boolean => c.used >= c.total;

/** 等级筛选的选项：背包里实际有的穿戴所需节点，从小到大（ISS-357）。 */
export function levelsOf(items: readonly BagItem[]): number[] {
  return [...new Set(items.flatMap((i) => (i.requiredNode === undefined ? [] : [i.requiredNode])))].sort((a, b) => a - b);
}
