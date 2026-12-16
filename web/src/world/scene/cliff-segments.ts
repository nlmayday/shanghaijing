// 阻挡朝镜头侧面的崖面切段（纯计算，不碰 PixiJS）：每条朝镜头的边按一段崖面的世界宽度切开，每段选一张崖面贴图。
// 选法按种子和段序号确定，相邻两段不用同一张（E 线交付的三段崖面可任意接续轮换）。
import { blockerSides, type Ring } from "./blocker-shape";

export interface CliffPoint {
  readonly x: number;
  readonly y: number;
}

export interface CliffSegment {
  /** 段的起点与终点（地面，米），沿边方向。 */
  readonly a: CliffPoint;
  readonly b: CliffPoint;
  readonly lengthM: number;
  /** 崖面贴图序号（0 起）。 */
  readonly variant: number;
  /** 受光面（与石台侧面同一判定）。 */
  readonly lit: boolean;
}

export interface CliffOptions {
  /** 一段崖面贴图覆盖的世界宽度（米）。 */
  readonly widthM: number;
  /** 可轮换的崖面张数。 */
  readonly variants: number;
  readonly seed: number;
}

/** 整数哈希（确定、分布够匀即可）。 */
function hash(seed: number, i: number): number {
  let h = Math.imul(seed ^ 0x9e3779b9, 0x85ebca6b) ^ Math.imul(i + 1, 0xc2b2ae35);
  h ^= h >>> 15;
  h = Math.imul(h, 0x27d4eb2f);
  return (h ^ (h >>> 13)) >>> 0;
}

const round = (v: number): number => Math.round(v * 1e6) / 1e6;

export function cliffSegments(ring: Ring, opts: CliffOptions): CliffSegment[] {
  if (ring.length < 3 || opts.widthM <= 0 || opts.variants <= 0) return [];
  const out: CliffSegment[] = [];
  let prev = -1;
  for (const side of blockerSides(ring, 1)) {
    const [p0, p1] = side.points;
    if (p0 === undefined || p1 === undefined) continue;
    const len = Math.hypot(p1.x - p0.x, p1.y - p0.y);
    const ux = (p1.x - p0.x) / len;
    const uy = (p1.y - p0.y) / len;
    for (let from = 0; from < len - 1e-9; from += opts.widthM) {
      const to = Math.min(len, from + opts.widthM);
      let variant = hash(opts.seed, out.length) % opts.variants;
      if (variant === prev && opts.variants > 1) variant = (variant + 1) % opts.variants;
      prev = variant;
      out.push({
        a: { x: round(p0.x + ux * from), y: round(p0.y + uy * from) },
        b: { x: round(p0.x + ux * to), y: round(p0.y + uy * to) },
        lengthM: round(to - from),
        variant,
        lit: side.lit,
      });
    }
  }
  return out;
}
