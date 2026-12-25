// 状态图标的显示顺序（P1-C11）：图标行有个数上限，控制状态（眩晕、沉默等，按轻重，P2-A02）最先，
// 再是护盾、霸体、破绽、剑气层数。
import type { HudStatus } from "../app/panels/hud/hud-types";
import { CONTROL_SEVERITY, controlRankOf } from "./control-state";

/** 优先显示的状态 ID（skill/status 表行 id）。 */
export const PRIORITY_STATUS_IDS: readonly string[] = ["shield", "super_armor", "flaw", "sword_qi"];

const rankOf = (id: string): number => {
  const control = controlRankOf(id);
  if (control >= 0) return control;
  const i = PRIORITY_STATUS_IDS.indexOf(id);
  return CONTROL_SEVERITY.length + (i === -1 ? PRIORITY_STATUS_IDS.length : i);
};

/** 优先状态按固定顺序在前，其余保持服务端给的顺序（稳定排序）。返回新数组。 */
export function orderStatuses(statuses: readonly HudStatus[]): readonly HudStatus[] {
  return [...statuses].sort((a, b) => rankOf(a.statusId) - rankOf(b.statusId));
}
