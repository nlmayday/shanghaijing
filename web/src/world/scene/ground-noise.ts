// 程序化地面的取值（P1 v0.1，地表图集到之前的占位）：纯函数，按格坐标哈希，同一坐标永远同一结果。
// 明暗斑块用平滑的值噪声，泥地色带用脊状噪声（取值靠近 0.5 的一条蜿蜒带），点缀按每平方米一次哈希。
import config from "../render-config.json";

const g = config.ground;
const DIRT_SEED_OFFSET = 7919;
const DECOR_SEED_OFFSET = 104729;
const JITTER_SEED_OFFSET = 15485863;
/** 色块在斑块噪声上叠加的每格抖动幅度（档位的一部分），免得斑块边缘太齐。 */
const TONE_JITTER = 0.3;
const U32 = 0x1_0000_0000;

/** 整数格坐标 → [0,1) 的确定性哈希。 */
export function hash2(ix: number, iy: number, seed: number): number {
  let h = Math.imul(ix | 0, 374761393) ^ Math.imul(iy | 0, 668265263) ^ Math.imul(seed | 0, 2246822519);
  h = Math.imul(h ^ (h >>> 13), 1274126177);
  h ^= h >>> 16;
  return (h >>> 0) / U32;
}

const smooth = (t: number): number => t * t * (3 - 2 * t);

/** 平滑值噪声：scale 是格点间距（与 x、y 同单位），结果在 [0,1)。 */
export function valueNoise(x: number, y: number, scale: number, seed: number): number {
  const fx = x / scale;
  const fy = y / scale;
  const x0 = Math.floor(fx);
  const y0 = Math.floor(fy);
  const tx = smooth(fx - x0);
  const ty = smooth(fy - y0);
  const a = hash2(x0, y0, seed);
  const b = hash2(x0 + 1, y0, seed);
  const c = hash2(x0, y0 + 1, seed);
  const d = hash2(x0 + 1, y0 + 1, seed);
  const top = a + (b - a) * tx;
  const bottom = c + (d - c) * tx;
  return top + (bottom - top) * ty;
}

export interface GroundCell {
  /** 明暗档：0 最暗，tones-1 最亮。 */
  readonly tone: number;
  readonly dirt: boolean;
}

/** 第 (ix, iy) 个色块（边长 cellM 米）。 */
export function groundCell(ix: number, iy: number): GroundCell {
  const x = (ix + 0.5) * g.cellM;
  const y = (iy + 0.5) * g.cellM;
  const n = valueNoise(x, y, g.patchM, g.seed) + (hash2(ix, iy, g.seed + JITTER_SEED_OFFSET) - 0.5) * TONE_JITTER;
  const tone = Math.max(0, Math.min(g.tones - 1, Math.floor(n * g.tones)));
  const ridge = Math.abs(valueNoise(x, y, g.dirtM, g.seed + DIRT_SEED_OFFSET) - 0.5);
  return { tone, dirt: ridge < g.dirtBand };
}

export interface GroundDecor {
  readonly kind: "tuft" | "pebble";
  /** 在这一平方米内的偏移（0 到 1）。 */
  readonly ox: number;
  readonly oy: number;
  /** 0 到 1 的大小变化。 */
  readonly size: number;
}

/** 第 (ix, iy) 平方米里的点缀；多数格子没有。 */
export function groundDecor(ix: number, iy: number): GroundDecor | null {
  const s = g.seed + DECOR_SEED_OFFSET;
  const roll = hash2(ix, iy, s);
  if (roll >= g.decorChance) return null;
  return {
    kind: roll < g.decorChance * g.tuftShare ? "tuft" : "pebble",
    ox: hash2(ix, iy, s + 1),
    oy: hash2(ix, iy, s + 2),
    size: hash2(ix, iy, s + 3),
  };
}
