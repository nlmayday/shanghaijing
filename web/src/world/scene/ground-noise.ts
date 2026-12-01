// 程序化地面的取值（P1 v0.1，地表图集到之前的占位）：纯函数，按格坐标哈希，同一坐标永远同一结果。
// 按材质（与烘焙地表层的材质名一致）取一套配色与点缀：明暗斑块用平滑的值噪声，点缀按每平方米一次哈希。
// 没有烘焙地表数据时，demoMaterialAt 给一个演示分布（草地上蜿蜒的泥路）。
import config from "../render-config.json";
import { PALETTE_KEYS, type PaletteKey } from "./palette";

const g = config.ground;
const DIRT_SEED_OFFSET = 7919;
const DECOR_SEED_OFFSET = 104729;
const JITTER_SEED_OFFSET = 15485863;
/** 色块在斑块噪声上叠加的每格抖动幅度（档位的一部分），免得斑块边缘太齐。 */
const TONE_JITTER = 0.3;
const U32 = 0x1_0000_0000;

export const GROUND_MATERIALS = ["grass", "dirt", "stone", "shallow_water"] as const;
export type GroundMaterial = (typeof GROUND_MATERIALS)[number];
export type DecorKind = "tuft" | "pebble" | "ripple";

interface MaterialStyle {
  readonly tones: readonly PaletteKey[];
  readonly decorChance: number;
  readonly decor: readonly (readonly [DecorKind, number])[];
  readonly seam: boolean;
}

const isPaletteKey = (k: string): k is PaletteKey => (PALETTE_KEYS as readonly string[]).includes(k);

function styleOf(raw: { tones: string[]; decorChance: number; decor: Record<string, number>; seam: boolean }): MaterialStyle {
  const tones = raw.tones.filter(isPaletteKey);
  if (tones.length !== raw.tones.length || tones.length === 0) throw new Error(`ground tones must be world palette keys: ${raw.tones.join(",")}`);
  const decor = Object.entries(raw.decor).map(([k, share]) => [k as DecorKind, share] as const);
  return { tones, decorChance: raw.decorChance, decor, seam: raw.seam };
}

const STYLES: Readonly<Record<GroundMaterial, MaterialStyle>> = {
  grass: styleOf(g.materials.grass),
  dirt: styleOf(g.materials.dirt),
  stone: styleOf(g.materials.stone),
  shallow_water: styleOf(g.materials.shallow_water),
};

/** 材质名 → 已知材质；不认识的按草地画。 */
export function materialOf(name: string): GroundMaterial {
  return (GROUND_MATERIALS as readonly string[]).includes(name) ? (name as GroundMaterial) : "grass";
}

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
  /** 这一格的颜色（世界调色板键）。 */
  readonly colorKey: PaletteKey;
  /** 画石缝（石板）。 */
  readonly seam: boolean;
}

/** 第 (ix, iy) 个色块（边长 cellM 米）在给定材质下的颜色。 */
export function groundCell(ix: number, iy: number, material: GroundMaterial): GroundCell {
  const style = STYLES[material];
  const x = (ix + 0.5) * g.cellM;
  const y = (iy + 0.5) * g.cellM;
  const n = valueNoise(x, y, g.patchM, g.seed) + (hash2(ix, iy, g.seed + JITTER_SEED_OFFSET) - 0.5) * TONE_JITTER;
  const tone = Math.max(0, Math.min(style.tones.length - 1, Math.floor(n * style.tones.length)));
  return { colorKey: style.tones[tone] ?? (style.tones[0] as PaletteKey), seam: style.seam };
}

export interface GroundDecor {
  readonly kind: DecorKind;
  /** 在这一平方米内的偏移（0 到 1）。 */
  readonly ox: number;
  readonly oy: number;
  /** 0 到 1 的大小变化。 */
  readonly size: number;
}

/** 第 (ix, iy) 平方米里的点缀（种类按材质）；多数格子没有。 */
export function groundDecor(ix: number, iy: number, material: GroundMaterial): GroundDecor | null {
  const style = STYLES[material];
  const s = g.seed + DECOR_SEED_OFFSET;
  const roll = hash2(ix, iy, s);
  if (roll >= style.decorChance) return null;
  let acc = 0;
  const pick = roll / style.decorChance;
  const kind = style.decor.find(([, share]) => (acc += share) > pick)?.[0] ?? style.decor[style.decor.length - 1]?.[0];
  if (kind === undefined) return null;
  return { kind, ox: hash2(ix, iy, s + 1), oy: hash2(ix, iy, s + 2), size: hash2(ix, iy, s + 3) };
}

/** 没有烘焙地表数据时的演示分布（米）：草地上一条条蜿蜒的泥路。合入地表层后由它的材质分布替换。 */
export function demoMaterialAt(x: number, y: number): GroundMaterial {
  const ridge = Math.abs(valueNoise(x, y, g.demoDirtM, g.seed + DIRT_SEED_OFFSET) - 0.5);
  return ridge < g.demoDirtBand ? "dirt" : "grass";
}

/** 演示分布加一块圆形石板地（米，例如营地），其余同 demoMaterialAt。 */
export function demoMaterialWithPlaza(centre: { x: number; y: number }, radiusM: number): (x: number, y: number) => GroundMaterial {
  return (x, y) => (Math.hypot(x - centre.x, y - centre.y) <= radiusM ? "stone" : demoMaterialAt(x, y));
}
