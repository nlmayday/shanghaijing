// 遮挡半透明（P1-C19）：自己被画在前面的大物体（单位精灵、地标）挡住时，把遮挡物变半透明，
// 让玩家始终看得见自己。只是画面，不影响判定。纯计算：先按世界距离筛出身边少量对象，
// 再比脚底排序键（world-projection.md §3：屏幕 y 大的画在上面）与屏幕包围框。
import config from "../render-config.json";
import { worldToScreen } from "../projection";

/** 画面上的竖直包围框：脚底在世界 (x,y)，左右各 halfWidthPx，向上 heightPx（基准像素）。 */
export interface OccluderBox {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  readonly halfWidthPx: number;
  readonly heightPx: number;
}

/** 挡住 self 的对象 ID：离 self 不超过 nearM 米、画在 self 前面、屏幕包围框相交。 */
export function occludersOf(self: OccluderBox, others: readonly OccluderBox[], nearM: number): Set<string> {
  const out = new Set<string>();
  const s = worldToScreen(self);
  const near2 = nearM * nearM;
  for (const o of others) {
    const dx = o.x - self.x;
    const dy = o.y - self.y;
    if (dx * dx + dy * dy > near2) continue;
    const p = worldToScreen(o);
    if (p.sy <= s.sy) continue;
    const xOverlap = Math.abs(p.sx - s.sx) < o.halfWidthPx + self.halfWidthPx;
    const yOverlap = p.sy - o.heightPx < s.sy && s.sy - self.heightPx < p.sy;
    if (xOverlap && yOverlap) out.add(o.id);
  }
  return out;
}

/** 遮挡物的透明度系数：挡住自己时取配置值，否则 1。 */
export function occlusionAlpha(occluding: boolean): number {
  return occluding ? config.occlusion.alpha : 1;
}

/** 判一个遮挡单位要不要保持不透明的事实（总指挥 2026-12-29）。 */
export interface KeepFacts {
  readonly isTarget: boolean;
  readonly hostileMonster: boolean;
  /** 与自己的世界距离（米）。 */
  readonly distM: number;
  /** 最近一次打中自己的表现时刻（毫秒）；没打过为 null。 */
  readonly attackedMeAtMs: number | null;
}

/** 当前目标、正在打自己的、近身的敌对怪物挡住自己时不淡化（看不清对手比被挡住更糟），改给自己画描边。 */
export function keepOpaque(f: KeepFacts, nowMs: number): boolean {
  if (f.isTarget) return true;
  if (f.hostileMonster && f.distM <= config.occlusion.keepHostileM) return true;
  return f.attackedMeAtMs !== null && nowMs - f.attackedMeAtMs <= config.occlusion.attackerMs;
}
