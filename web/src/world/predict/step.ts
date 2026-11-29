// 单步位移：在烘焙阻挡上推进一个浮点位置（毫米）。判定一律用整数毫米的边表（isSegmentBlocked）。
import { isSegmentBlocked } from "./bake-map";
import type { BakedMap } from "./bake-types";

export interface Pos {
  readonly x: number;
  readonly y: number;
}

const BISECT_ROUNDS = 10;
const MDEG_PER_RAD = (180 / Math.PI) * 1000;
const FULL_TURN_MDEG = 360_000;

/** 方向（任意长度向量）换成千分之一度，0 朝东、逆时针，范围 [0, 360000)。 */
export function angleMdegOf(dx: number, dy: number): number {
  const a = Math.round(Math.atan2(dy, dx) * MDEG_PER_RAD);
  return ((a % FULL_TURN_MDEG) + FULL_TURN_MDEG) % FULL_TURN_MDEG;
}

/** 与服务端一致：用量化后的角度还原单位方向，两端走同一条直线。 */
export function unitOfAngle(angleMdeg: number): Pos {
  const r = angleMdeg / MDEG_PER_RAD;
  return { x: Math.cos(r), y: Math.sin(r) };
}

const rounded = (p: Pos): readonly [number, number] => [Math.round(p.x), Math.round(p.y)];

/** from 到 to 这一步能走返回 true；落在同一个整数毫米点上不必检查。 */
export function stepClear(map: BakedMap, from: Pos, to: Pos): boolean {
  const [ax, ay] = rounded(from);
  const [bx, by] = rounded(to);
  if (ax === bx && ay === by) return true;
  return !isSegmentBlocked(map, ax, ay, bx, by);
}

/**
 * 朝单位方向 (dx,dy) 走 dist 毫米。整步被挡时先贴到最近能到的点，已经贴着时沿墙滑动（只走一个轴）。
 * 返回新位置；一步也走不了返回原位置对象。
 */
export function walkDirection(map: BakedMap, from: Pos, dx: number, dy: number, dist: number): Pos {
  const full: Pos = { x: from.x + dx * dist, y: from.y + dy * dist };
  if (stepClear(map, from, full)) return full;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < BISECT_ROUNDS; i += 1) {
    const mid = (lo + hi) / 2;
    if (stepClear(map, from, { x: from.x + dx * dist * mid, y: from.y + dy * dist * mid })) lo = mid;
    else hi = mid;
  }
  const reach: Pos = { x: from.x + dx * dist * lo, y: from.y + dy * dist * lo };
  if (Math.hypot(reach.x - from.x, reach.y - from.y) >= 1) return reach;
  const alongX: Pos = { x: full.x, y: from.y };
  const alongY: Pos = { x: from.x, y: full.y };
  if (full.x !== from.x && stepClear(map, from, alongX)) return alongX;
  if (full.y !== from.y && stepClear(map, from, alongY)) return alongY;
  return from;
}
