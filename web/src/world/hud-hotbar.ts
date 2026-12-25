// 世界侧给快捷栏取数（P2-C17）：把布局与背包里的堆叠整理成各格的展示数据，并选出按键时要用的那一堆。
// 数量是服务端视图里各堆叠数量之和，冷却是服务端到期时刻换成的剩余（见 bag-cooldown.ts）；这里不算任何冷却或数值。
import type { ResourceId } from "../assets/manifest";
import type { BagItem } from "../app/panels/bag/bag-model";
import { cellKeyOf, type HotbarLayout, type HotbarStore } from "../app/panels/hud/hotbar-layout";
import type { HudHotbarCell } from "../app/panels/hud/hotbar-types";

/** 之前见过的物品名与图标：数量变成 0、背包里没有这个物品时，格子仍显示它。 */
export interface KnownItem {
  readonly name: string;
  readonly iconId?: ResourceId | undefined;
  /** 冷却组：数量变 0 后格子仍按它显示冷却。 */
  readonly cooldownGroup?: string | undefined;
}

const isConsumableOf = (i: BagItem, templateId: string): boolean => i.category === "consumable" && i.templateId === templateId;
const isCooling = (i: BagItem): boolean => i.cooldown !== undefined && i.cooldown.leftMs > 0;

type CooldownOf = (group: string) => HudHotbarCell["cooldown"];

function cellOf(templateId: string, stacks: readonly BagItem[], known: KnownItem | undefined, fallbackName: (templateId: string) => string, cooldownOf: CooldownOf | undefined): HudHotbarCell {
  const first = stacks[0];
  const count = stacks.reduce((sum, s) => sum + s.count, 0);
  const cooling = stacks.find(isCooling) ?? zeroCountCooling(stacks, known, cooldownOf);
  const name = first?.name ?? known?.name ?? fallbackName(templateId);
  const iconId = first?.iconId ?? known?.iconId;
  return {
    templateId,
    name,
    ...(iconId === undefined ? {} : { iconId }),
    count,
    ...(cooling?.cooldown === undefined ? {} : { cooldown: cooling.cooldown }),
    pending: stacks.some((s) => s.pending === true),
    ...(first?.tip === undefined ? {} : { tip: first.tip }),
  };
}

/** 背包里没有这个物品时，按记住的冷却组取冷却（包成一个只带冷却的占位，供 cellOf 统一取用）。 */
function zeroCountCooling(stacks: readonly BagItem[], known: KnownItem | undefined, cooldownOf: CooldownOf | undefined): { readonly cooldown?: HudHotbarCell["cooldown"] } | undefined {
  if (stacks.length > 0 || known?.cooldownGroup === undefined || cooldownOf === undefined) return undefined;
  const cooldown = cooldownOf(known.cooldownGroup);
  return cooldown === undefined ? undefined : { cooldown };
}

export function hotbarCells(layout: HotbarLayout, items: readonly BagItem[], known: ReadonlyMap<string, KnownItem>, fallbackName: (templateId: string) => string, cooldownOf?: CooldownOf): ReadonlyMap<string, HudHotbarCell> {
  const cells = new Map<string, HudHotbarCell>();
  for (const c of layout.slots) {
    const key = cellKeyOf(c.bar, c.slot);
    if (c.entry.kind !== "item" || key === null) continue;
    const id = c.entry.itemTemplateId;
    cells.set(key, cellOf(id, items.filter((i) => isConsumableOf(i, id)), known.get(id), fallbackName, cooldownOf));
  }
  return cells;
}

/** 按键使用时选哪一堆：第一堆有数量的消耗品；冷却中或同模板有堆叠正在等服务端结果时不发（同格不重复发）（返回 null）。 */
export function stackToUse(items: readonly BagItem[], templateId: string): string | null {
  const stacks = items.filter((i) => isConsumableOf(i, templateId));
  if (stacks.some(isCooling) || stacks.some((s) => s.pending === true)) return null;
  return stacks.find((s) => s.count > 0 && s.pending !== true)?.instanceId ?? null;
}

/** 改布局并整份保存（带期望版本）；版本过期时基于最新布局重做一次。返回最终结果。 */
export function updateLayout(store: HotbarStore, change: (layout: HotbarLayout) => HotbarLayout): "ok" | "stale" | "invalid" {
  const current = store.load();
  const first = store.save(change(current), current.version);
  if (first.kind !== "stale") return first.kind;
  const retry = store.save(change(first.layout), first.layout.version);
  return retry.kind;
}
