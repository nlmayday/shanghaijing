// 任务交互点（P2-S07f）：哪些地图标记在等交互、身边最近的是哪个。只用来决定显不显示交互按钮；
// 能不能交互（距离、条件、启用）由服务端在 InteractRequest 里判定，客户端不自己推进任务。
import { QuestState, type QuestTrack } from "../../gen/shj/v1/world_progress_pb";
import type { BakedMarker } from "../predict/bake-types";

/** 进行中任务里未完成、带交互点的目标所等的标记 ID。 */
export function pendingInteractIds(quests: readonly QuestTrack[]): ReadonlySet<string> {
  const ids = new Set<string>();
  for (const q of quests) {
    if (q.state !== QuestState.ACTIVE) continue;
    for (const o of q.objectives) if (!o.done && o.interactMarkerId !== "") ids.add(o.interactMarkerId);
  }
  return ids;
}

export interface NearInteract {
  readonly markerId: string;
  readonly distM: number;
}

/** 半径（米）内最近的、在等交互的 INTERACT 标记；没有为 null。距离保留一位小数。 */
export function nearestInteract(markers: readonly Pick<BakedMarker, "id" | "type" | "xMm" | "yMm">[], pending: ReadonlySet<string>, pos: { readonly x: number; readonly y: number }, radiusM: number): NearInteract | null {
  let best: NearInteract | null = null;
  for (const m of markers) {
    if (m.type !== "INTERACT" || !pending.has(m.id)) continue;
    const d = Math.hypot(m.xMm / 1000 - pos.x, m.yMm / 1000 - pos.y);
    if (d <= radiusM && (best === null || d < best.distM)) best = { markerId: m.id, distM: Math.round(d * 10) / 10 };
  }
  return best;
}
