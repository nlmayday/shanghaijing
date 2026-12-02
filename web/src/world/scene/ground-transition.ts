// 过渡块选择（P1-E06）：材质对 → 图集里的过渡母块与是否翻转；过渡条带的裁切段与宽度。纯计算，不碰 PixiJS。
// 母块是“A 材质在上半、B 在下半”，左右边界可平铺。条带沿边界铺，u 沿边界方向（左右平铺），v 横跨边界：
// 外侧是 A 时 v=0 在外侧（原样），外侧是 B 时 v=1 在外侧（上下翻转）。
import { ATLAS, type Tile } from "./atlas-layout";

export interface Transition {
  /** 过渡贴图的键（MaterialTextures 里的名字）。 */
  readonly key: string;
  readonly tile: Tile;
  /** true：外侧是母块的 B（下半），条带上下翻转。 */
  readonly flip: boolean;
}

const PAIRS = ATLAS.transitions as unknown as Readonly<Record<string, Tile>>;
const KNOWN = ATLAS.materials as unknown as Readonly<Record<string, Tile>>;
const FALLBACK = "grass";

export function transitionKey(a: string, b: string): string {
  return `${a}>${b}`;
}

/** 不认识的材质按草地（与 tileOf 一致）。 */
const known = (m: string): string => (KNOWN[m] === undefined ? FALLBACK : m);

/** 外侧材质 outer、内侧材质 inner 的交界用哪块过渡母块、要不要翻转；同材质或没有对应母块时为 null。 */
export function transitionFor(outer: string, inner: string): Transition | null {
  const a = known(outer);
  const b = known(inner);
  if (a === b) return null;
  const straight = PAIRS[transitionKey(a, b)];
  if (straight) return { key: transitionKey(a, b), tile: straight, flip: false };
  const flipped = PAIRS[transitionKey(b, a)];
  return flipped ? { key: transitionKey(b, a), tile: flipped, flip: true } : null;
}

/** 从母块里取的竖直段（像素，母块内）与两头渐隐的像素数。 */
export function edgeCrop(cellPx: number = ATLAS.tilePx): { y: number; h: number; fadePx: number } {
  const { cropTop, cropBottom, fade } = ATLAS.edge;
  const y = Math.round(cropTop * cellPx);
  const h = Math.round((cropBottom - cropTop) * cellPx);
  return { y, h, fadePx: Math.round(fade * h) };
}

/** 条带半宽（米）：裁切段与基础块同一比例（一格 tilePx 像素 = tileMeters 米）。 */
export function stripHalfWidthM(): number {
  return ((ATLAS.edge.cropBottom - ATLAS.edge.cropTop) * ATLAS.tileMeters) / 2;
}
