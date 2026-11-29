// 寻路数据源：把烘焙产物的阻挡边表还原成 P0 navgrid.ts 吃的多边形（米）。
// 寻路只为生成意图；站立与穿越的最终判定仍是 bake-map.ts 的整数边表，路径要用 verifyPath 复核。
import type { WhiteboxMap } from "../map";
import { isSegmentBlocked } from "./bake-map";
import type { BakedMap } from "./bake-types";

const MM_PER_M = 1000;

export function whiteboxFromBake(map: BakedMap, spawnMm: { xMm: number; yMm: number }): WhiteboxMap {
  return {
    id: map.mapId,
    unit: "m",
    bounds: { width: map.widthMm / MM_PER_M, height: map.heightMm / MM_PER_M },
    cameraZoom: 1,
    spawn: { x: spawnMm.xMm / MM_PER_M, y: spawnMm.yMm / MM_PER_M },
    blockers: map.blockers.map((b) => ({ id: b.id, polygon: b.edges.map((e) => [e[0] / MM_PER_M, e[1] / MM_PER_M] as const) })),
    zones: [],
    landmarks: [],
  };
}

/** 从 from 起依次经过路点，每一段都不被挡才算通过（整数毫米边表判定）。 */
export function verifyPath(map: BakedMap, from: { xMm: number; yMm: number }, waypoints: readonly { xMm: number; yMm: number }[]): boolean {
  let cur = from;
  for (const w of waypoints) {
    if (isSegmentBlocked(map, cur.xMm, cur.yMm, w.xMm, w.yMm)) return false;
    cur = w;
  }
  return true;
}
