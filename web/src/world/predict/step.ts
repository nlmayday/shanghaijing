// 点地路径的单步判定与方向量化。判定一律用整数毫米的边表（isSegmentBlocked）。
// 方向行走（含贴墙滑）在 leg.ts，与服务端 world/move 同样取整。
import { isSegmentBlocked } from "./bake-map";
import type { BakedMap } from "./bake-types";

export interface Pos {
  readonly x: number;
  readonly y: number;
}

const MDEG_PER_RAD = (180 / Math.PI) * 1000;
const FULL_TURN_MDEG = 360_000;

/** 方向（任意长度向量）换成千分之一度，0 朝东、逆时针，范围 [0, 360000)。 */
export function angleMdegOf(dx: number, dy: number): number {
  const a = Math.round(Math.atan2(dy, dx) * MDEG_PER_RAD);
  return ((a % FULL_TURN_MDEG) + FULL_TURN_MDEG) % FULL_TURN_MDEG;
}

const rounded = (p: Pos): readonly [number, number] => [Math.round(p.x), Math.round(p.y)];

/** from 到 to 这一步能走返回 true；落在同一个整数毫米点上不必检查。 */
export function stepClear(map: BakedMap, from: Pos, to: Pos): boolean {
  const [ax, ay] = rounded(from);
  const [bx, by] = rounded(to);
  if (ax === bx && ay === by) return true;
  return !isSegmentBlocked(map, ax, ay, bx, by);
}
