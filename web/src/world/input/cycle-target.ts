// 目标切换（P1-C09；总指挥 2026-12-26 手感裁定②）：正在打自己的排在前面，其余在后，各自按离自己的距离由近到远；
// 只在 maxRangeMm 内选。只产出“下一个选谁”，不触发追击。
import type { PositionMm } from "../../state/world/types";

export interface CycleCandidate {
  readonly id: bigint;
  readonly position: PositionMm;
}

export interface CycleOptions {
  /** 最近一段时间打过自己的实体（排在前面）。 */
  readonly attackers?: ReadonlySet<bigint>;
  /** 选目标的半径；不给不限。 */
  readonly maxRangeMm?: number;
}

const byId = (a: bigint, b: bigint): number => (a < b ? -1 : a > b ? 1 : 0);

export function nextTargetId(candidates: readonly CycleCandidate[], self: PositionMm, current: bigint | null, opts: CycleOptions = {}): bigint | null {
  const attackers = opts.attackers ?? new Set<bigint>();
  const limit = opts.maxRangeMm ?? Number.POSITIVE_INFINITY;
  const ranked = candidates
    .map((c) => ({ id: c.id, d: Math.hypot(c.position.xMm - self.xMm, c.position.yMm - self.yMm), hot: attackers.has(c.id) ? 0 : 1 }))
    .filter((r) => r.d <= limit)
    .sort((a, b) => a.hot - b.hot || a.d - b.d || byId(a.id, b.id));
  const first = ranked[0];
  if (!first) return null;
  const at = current === null ? -1 : ranked.findIndex((r) => r.id === current);
  if (at < 0) return first.id;
  return (ranked[(at + 1) % ranked.length] ?? first).id;
}
