// 目标切换（P1-C09）：按离自己的距离由近到远轮换可选目标。只产出“下一个选谁”，不触发追击。
import type { PositionMm } from "../../state/world/types";

export interface CycleCandidate {
  readonly id: bigint;
  readonly position: PositionMm;
}

export function nextTargetId(candidates: readonly CycleCandidate[], self: PositionMm, current: bigint | null): bigint | null {
  const ranked = candidates
    .map((c) => ({ id: c.id, d: Math.hypot(c.position.xMm - self.xMm, c.position.yMm - self.yMm) }))
    .sort((a, b) => a.d - b.d || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  const first = ranked[0];
  if (!first) return null;
  const at = current === null ? -1 : ranked.findIndex((r) => r.id === current);
  if (at < 0) return first.id;
  return (ranked[(at + 1) % ranked.length] ?? first).id;
}
