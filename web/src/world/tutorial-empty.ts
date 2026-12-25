// 教学高亮只框当前有可见内容的 HUD 元素（总指挥 2026-12-26）：目标框没有选中目标、拾取列表没有掉落也没有提示时算空着，
// 不画空框；内容出现后再框上。判断口径与 HUD 自己显示与否一致（拾取列表去掉已到期的掉落）。
import type { HudElement } from "../app/panels/hud/hud-elements";
import type { LootListView } from "../app/panels/loot/LootList";
import { visibleDrops } from "../app/panels/loot/loot-model";

export interface HudContent {
  readonly hasTarget: boolean;
  /** 拾取列表当前视图；没有拾取源时为 null。 */
  readonly loot: LootListView | null;
  readonly nowMs: number;
}

function lootEmpty(loot: LootListView | null, nowMs: number): boolean {
  if (loot === null || loot.phase !== "ready") return loot === null;
  return visibleDrops(loot.drops, nowMs).length === 0 && loot.notices.length === 0;
}

export function emptyHudOf(content: HudContent): (element: HudElement) => boolean {
  return (element) => {
    if (element === "target") return !content.hasTarget;
    if (element === "loot") return lootEmpty(content.loot, content.nowMs);
    return false;
  };
}
