// 点地路径提交前的简化（DEC-2026-129 补充）：先拉直，再去掉共线点。
// 拉直用整数边表判定（与服务端同一条规则），只有整段不被挡才跳过中间点；终点永远保留。
import type { PositionMm } from "../../state/world/types";
import { isSegmentBlocked } from "./bake-map";
import type { BakedMap } from "./bake-types";

/** 从 anchor 出发能一直走到的最远路点下标；一个都到不了返回 from（至少前进一个点）。 */
function farthestVisible(map: BakedMap, anchor: PositionMm, pts: readonly PositionMm[], from: number): number {
  for (let j = pts.length - 1; j > from; j--) {
    const w = pts[j] as PositionMm;
    if (!isSegmentBlocked(map, anchor.xMm, anchor.yMm, w.xMm, w.yMm)) return j;
  }
  return from;
}

function straighten(map: BakedMap, from: PositionMm, pts: readonly PositionMm[]): PositionMm[] {
  const out: PositionMm[] = [];
  let anchor = from;
  let i = 0;
  while (i < pts.length) {
    const j = farthestVisible(map, anchor, pts, i);
    anchor = pts[j] as PositionMm;
    out.push(anchor);
    i = j + 1;
  }
  return out;
}

/** b 在 a→c 的直线上（偏离不超过 epsMm）且在 a、c 之间（不是折返）。 */
function isCollinearBetween(a: PositionMm, b: PositionMm, c: PositionMm, epsMm: number): boolean {
  const acx = c.xMm - a.xMm;
  const acy = c.yMm - a.yMm;
  const len = Math.hypot(acx, acy);
  if (len === 0) return false;
  const cross = Math.abs(acx * (b.yMm - a.yMm) - acy * (b.xMm - a.xMm));
  const along = (acx * (b.xMm - a.xMm) + acy * (b.yMm - a.yMm)) / len;
  return cross / len <= epsMm && along > 0 && along < len;
}

function dropCollinear(from: PositionMm, pts: readonly PositionMm[], epsMm: number): PositionMm[] {
  const out: PositionMm[] = [];
  pts.forEach((p, i) => {
    const prev = out.length > 0 ? (out[out.length - 1] as PositionMm) : from;
    const next = pts[i + 1];
    if (next && isCollinearBetween(prev, p, next, epsMm)) return;
    out.push(p);
  });
  return out;
}

export function simplifyPath(map: BakedMap, from: PositionMm, waypoints: readonly PositionMm[], collinearEpsMm: number): PositionMm[] {
  if (waypoints.length === 0) return [];
  return dropCollinear(from, straighten(map, from, waypoints), collinearEpsMm);
}
