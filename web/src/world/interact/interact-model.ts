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

/** 交互按钮出现、光圈亮一档的距离（米，界面参数；服务端按标记半径 2.5 m 判定）。 */
export const INTERACT_NEAR_M = 2;

/** 半径内最近的交互点 ID；没有为 null。 */
export function nearestPointId(points: readonly InteractPoint[], pos: { readonly x: number; readonly y: number }, radiusM: number): string | null {
  let best: { readonly id: string; readonly d: number } | null = null;
  for (const p of points) {
    const d = Math.hypot(p.xMm / 1000 - pos.x, p.yMm / 1000 - pos.y);
    if (d <= radiusM && (best === null || d < best.d)) best = { id: p.markerId, d };
  }
  return best?.id ?? null;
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

export interface InteractPoint {
  readonly markerId: string;
  readonly xMm: number;
  readonly yMm: number;
}

/**
 * 要画光圈与小地图任务点的交互点（总指挥 2026-12-26）：进行中任务里未完成、带交互点、目标在本图且服务端给了位置的目标。
 * 进度全看服务端下发的 done 与任务状态，客户端不自己判断；同一标记只出一个点。
 */
export function interactPointsOf(quests: readonly QuestTrack[], mapId: string): readonly InteractPoint[] {
  const points = new Map<string, InteractPoint>();
  for (const q of quests) {
    if (q.state !== QuestState.ACTIVE) continue;
    for (const o of q.objectives) {
      if (o.done || o.interactMarkerId === "" || o.targetMapId !== mapId || o.targetPosition === undefined) continue;
      if (!points.has(o.interactMarkerId)) points.set(o.interactMarkerId, { markerId: o.interactMarkerId, xMm: o.targetPosition.xMm, yMm: o.targetPosition.yMm });
    }
  }
  return [...points.values()];
}
