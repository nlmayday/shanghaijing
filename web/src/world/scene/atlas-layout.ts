// 地表图集铺贴的纯计算（P1-C20）：切片、俯视到等距的仿射矩阵、材质边缘抖动、路线带的形状。不碰 PixiJS。
import type { BakedGroundPath, PointMm } from "../predict/bake-types";
import { worldToScreen } from "../projection";
import config from "../render-config.json";

export const ATLAS = config.ground.atlas;
const MM_PER_M = 1000;

export type Tile = readonly [col: number, row: number];
export type Pt = readonly [x: number, y: number];

const TILES = ATLAS.materials as unknown as Readonly<Record<string, Tile>>;

/** 材质名到图集格；不认识的按草地。 */
export function tileOf(material: string): Tile {
  return TILES[material] ?? (TILES["grass"] as Tile);
}

export function atlasTileRect([col, row]: Tile): { x: number; y: number; w: number; h: number } {
  return { x: col * ATLAS.tilePx, y: row * ATLAS.tilePx, w: ATLAS.tilePx, h: ATLAS.tilePx };
}

/** 世界米坐标 (x, y) → 屏幕逻辑像素的仿射矩阵：sx = a·x + c·y + tx，sy = b·x + d·y + ty。 */
export function projectionMatrix(): { a: number; b: number; c: number; d: number; tx: number; ty: number } {
  const o = worldToScreen({ x: 0, y: 0 });
  const ex = worldToScreen({ x: 1, y: 0 });
  const ey = worldToScreen({ x: 0, y: 1 });
  return { a: ex.sx - o.sx, b: ex.sy - o.sy, c: ey.sx - o.sx, d: ey.sy - o.sy, tx: o.sx, ty: o.sy };
}

/** 确定性的 [-1, 1) 噪声（按点坐标与种子哈希）。 */
function noise(x: number, y: number, seed: number): number {
  let h = Math.imul(Math.round(x * 1000) ^ seed, 0x27d4eb2d) ^ Math.imul(Math.round(y * 1000), 0x165667b1);
  h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d);
  h ^= h >>> 13;
  return ((h >>> 0) / 0x100000000) * 2 - 1;
}

/** 把闭合多边形的每条边按 step 米细分，细分点沿边的法向偏移不超过 amp 米（顶点不动）。 */
export function jitterRing(points: readonly Pt[], step: number, amp: number, seed: number): Pt[] {
  const out: Pt[] = [];
  for (let i = 0; i < points.length; i += 1) {
    const a = points[i] as Pt;
    const b = points[(i + 1) % points.length] as Pt;
    const len = Math.hypot(b[0] - a[0], b[1] - a[1]);
    const n = Math.max(1, Math.ceil(len / step));
    const nx = len === 0 ? 0 : -(b[1] - a[1]) / len;
    const ny = len === 0 ? 0 : (b[0] - a[0]) / len;
    out.push(a);
    for (let k = 1; k < n; k += 1) {
      const x = a[0] + ((b[0] - a[0]) * k) / n;
      const y = a[1] + ((b[1] - a[1]) * k) / n;
      const off = amp * noise(x, y, seed);
      out.push([x + nx * off, y + ny * off]);
    }
  }
  return out;
}

export type PathShape = { readonly kind: "quad"; readonly points: readonly [Pt, Pt, Pt, Pt] } | { readonly kind: "circle"; readonly x: number; readonly y: number; readonly r: number };

const toM = (p: PointMm): Pt => [p[0] / MM_PER_M, p[1] / MM_PER_M];

/** 路线带（米）：每段一个宽 widthMm 的四边形，每个折点一个半宽圆，并集即带宽内区域。 */
export function pathShapes(path: BakedGroundPath): PathShape[] {
  const half = path.widthMm / MM_PER_M / 2;
  const pts = path.pointsMm.map(toM);
  const shapes: PathShape[] = pts.map(([x, y]) => ({ kind: "circle", x, y, r: half }));
  for (let i = 1; i < pts.length; i += 1) {
    const [ax, ay] = pts[i - 1] as Pt;
    const [bx, by] = pts[i] as Pt;
    const len = Math.hypot(bx - ax, by - ay) || 1;
    const nx = (-(by - ay) / len) * half;
    const ny = ((bx - ax) / len) * half;
    shapes.push({ kind: "quad", points: [[ax + nx, ay + ny], [bx + nx, by + ny], [bx - nx, by - ny], [ax - nx, ay - ny]] });
  }
  return shapes;
}
