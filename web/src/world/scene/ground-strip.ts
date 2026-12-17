// 沿材质边界的过渡条带（P1-C19）。纯计算，不碰 PixiJS。
// 边界（闭合多边形，米）每条边铺一个四边形，横跨边界、宽 2×半宽；外侧材质逐段取样，按材质对选过渡母块。
// u 沿边界累计长度（母块左右可平铺，相邻段接得上），v 横跨边界。四边形按地面块裁切后按母块分组成网格，
// 每块只画自己范围内的部分，相邻块不会把渐隐边叠两遍。
import type { AtlasSpec, Pt } from "./atlas-layout";
import { pointInRing, signedArea } from "./ground-outline";
import { transitionFor } from "./ground-transition";

/** 带贴图坐标的点：x、y（米）、u、v。 */
export type UvPt = readonly [x: number, y: number, u: number, v: number];

export interface StripQuad {
  readonly key: string;
  /** 外侧起点、外侧终点、内侧终点、内侧起点。 */
  readonly pts: readonly [UvPt, UvPt, UvPt, UvPt];
}

export interface StripOptions {
  readonly halfWidthM: number;
  readonly tileMeters: number;
  /** 尖角处斜接长度上限（倍半宽）。 */
  readonly maxMiter: number;
  /** 判断外侧材质时，从边中点向外取样的距离（米）；默认半宽的一半。 */
  readonly sampleOutM?: number;
  /** 给了就先把边切成不长于它的小段（米），交接处少铺的硬边不超过一小段。 */
  readonly subdivideM?: number;
  /** 点落在别的同材质要素里返回 true：两端任一落在里面的段不铺（广场接石巷处不插草色楔子）。 */
  readonly buried?: (p: Pt) => boolean;
  /** 这张地图的图集（选过渡母块用）；默认图集 ATLAS。 */
  readonly atlas?: AtlasSpec;
}

export interface RectM {
  readonly x0: number;
  readonly y0: number;
  readonly x1: number;
  readonly y1: number;
}

export interface MeshData {
  readonly vertices: Float32Array;
  readonly uvs: Float32Array;
  readonly indices: Uint32Array;
}

const EPS = 1e-9;

/** 每条边的外法向（单位向量），与多边形绕向无关。 */
function outwardNormals(ring: readonly Pt[]): Pt[] {
  const ccw = signedArea(ring) > 0;
  return ring.map((a, i) => {
    const b = ring[(i + 1) % ring.length] as Pt;
    const len = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
    const dx = (b[0] - a[0]) / len;
    const dy = (b[1] - a[1]) / len;
    return ccw ? [dy, -dx] : [-dy, dx];
  });
}

/** 顶点处的斜接偏移方向（已乘斜接系数，夹在 maxMiter 内）。 */
function miters(normals: readonly Pt[], maxMiter: number): Pt[] {
  return normals.map((n1, i) => {
    const n0 = normals[(i - 1 + normals.length) % normals.length] as Pt;
    const mx = n0[0] + n1[0];
    const my = n0[1] + n1[1];
    const ml = Math.hypot(mx, my);
    if (ml < EPS) return n1;
    const cos = (mx / ml) * n1[0] + (my / ml) * n1[1];
    const k = Math.min(maxMiter, 1 / Math.max(cos, EPS));
    return [(mx / ml) * k, (my / ml) * k];
  });
}

/** 轮廓向内收 d 米（按斜接方向，尖角夹在 maxMiter 内）；崖顶外圈留岩石、里面铺草用。 */
export function insetRing(ring: readonly Pt[], d: number, maxMiter: number): Pt[] {
  if (ring.length < 3) return [...ring];
  const miter = miters(outwardNormals(ring), maxMiter);
  return ring.map((p, i) => {
    const m = miter[i] as Pt;
    return [p[0] - m[0] * d, p[1] - m[1] * d];
  });
}

/** 点到线段的距离（米）。 */
function segDist(p: Pt, a: Pt, b: Pt): number {
  const dx = b[0] - a[0];
  const dy = b[1] - a[1];
  const l2 = dx * dx + dy * dy;
  const t = l2 < EPS ? 0 : Math.max(0, Math.min(1, ((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / l2));
  return Math.hypot(p[0] - (a[0] + dx * t), p[1] - (a[1] + dy * t));
}

/** 点在轮廓里，或离轮廓边不到 tol 米（石巷端头正好落在广场边上也算埋住）。 */
export function nearOrInside(p: Pt, ring: readonly Pt[], tol: number): boolean {
  if (pointInRing(p, ring)) return true;
  return ring.some((a, i) => segDist(p, a, ring[(i + 1) % ring.length] as Pt) < tol);
}

/** 把每条边切成不长于 maxM 的小段（共线插点，不改形状）。 */
export function subdivideRing(ring: readonly Pt[], maxM: number): Pt[] {
  if (!(maxM > 0)) return [...ring];
  return ring.flatMap((a, i) => {
    const b = ring[(i + 1) % ring.length] as Pt;
    const n = Math.max(1, Math.ceil(Math.hypot(b[0] - a[0], b[1] - a[1]) / maxM));
    return Array.from({ length: n }, (_, k): Pt => [a[0] + ((b[0] - a[0]) * k) / n, a[1] + ((b[1] - a[1]) * k) / n]);
  });
}

/** 边界条带的四边形。outerAt 收到边中点向外取样的点，返回那里的材质。 */
export function stripQuads(source: readonly Pt[], inner: string, outerAt: (sample: Pt) => string, o: StripOptions): StripQuad[] {
  if (source.length < 3) return [];
  const ring = o.subdivideM === undefined ? source : subdivideRing(source, o.subdivideM);
  const buried = o.buried ?? ((): boolean => false);
  const normals = outwardNormals(ring);
  const miter = miters(normals, o.maxMiter);
  const sampleOut = o.sampleOutM ?? o.halfWidthM / 2;
  const h = o.halfWidthM;
  const out: StripQuad[] = [];
  let s = 0;
  for (let i = 0; i < ring.length; i += 1) {
    const j = (i + 1) % ring.length;
    const a = ring[i] as Pt;
    const b = ring[j] as Pt;
    const n = normals[i] as Pt;
    const len = Math.hypot(b[0] - a[0], b[1] - a[1]);
    const u0 = s / o.tileMeters;
    s += len;
    const u1 = s / o.tileMeters;
    const sample: Pt = [(a[0] + b[0]) / 2 + n[0] * sampleOut, (a[1] + b[1]) / 2 + n[1] * sampleOut];
    const t = transitionFor(outerAt(sample), inner, o.atlas);
    if (len < EPS || t === null || buried(a) || buried(b)) continue;
    const vo = t.flip ? 1 : 0;
    const vi = 1 - vo;
    const ma = miter[i] as Pt;
    const mb = miter[j] as Pt;
    out.push({
      key: t.key,
      pts: [
        [a[0] + ma[0] * h, a[1] + ma[1] * h, u0, vo],
        [b[0] + mb[0] * h, b[1] + mb[1] * h, u1, vo],
        [b[0] - mb[0] * h, b[1] - mb[1] * h, u1, vi],
        [a[0] - ma[0] * h, a[1] - ma[1] * h, u0, vi],
      ],
    });
  }
  return out;
}

/** 点 p 外侧的材质：除 self 以外、按铺贴顺序最上层包含 p 的要素；都不包含时是默认材质。 */
export function materialOutside(rings: readonly { readonly material: string; readonly ring: readonly Pt[] }[], self: number, p: Pt, fallback: string): string {
  for (let i = rings.length - 1; i >= 0; i -= 1) {
    const r = rings[i];
    if (i !== self && r && pointInRing(p, r.ring)) return r.material;
  }
  return fallback;
}

type Plane = { readonly axis: 0 | 1; readonly bound: number; readonly keepAbove: boolean };

function clipPlane(poly: readonly UvPt[], pl: Plane): UvPt[] {
  const inside = (p: UvPt): boolean => (pl.keepAbove ? p[pl.axis] >= pl.bound : p[pl.axis] <= pl.bound);
  const cut = (a: UvPt, b: UvPt): UvPt => {
    const t = (pl.bound - a[pl.axis]) / (b[pl.axis] - a[pl.axis]);
    const m = [0, 1, 2, 3].map((k) => (a[k] as number) + ((b[k] as number) - (a[k] as number)) * t);
    m[pl.axis] = pl.bound;
    return m as unknown as UvPt;
  };
  const out: UvPt[] = [];
  poly.forEach((cur, i) => {
    const prev = poly[(i - 1 + poly.length) % poly.length] as UvPt;
    if (inside(cur)) {
      if (!inside(prev)) out.push(cut(prev, cur));
      out.push(cur);
    } else if (inside(prev)) out.push(cut(prev, cur));
  });
  return out;
}

/** 把凸多边形裁到矩形内（Sutherland–Hodgman），uv 按比例插值。 */
export function clipToRect(poly: readonly UvPt[], r: RectM): UvPt[] {
  const planes: Plane[] = [
    { axis: 0, bound: r.x0, keepAbove: true },
    { axis: 0, bound: r.x1, keepAbove: false },
    { axis: 1, bound: r.y0, keepAbove: true },
    { axis: 1, bound: r.y1, keepAbove: false },
  ];
  return planes.reduce<UvPt[]>((acc, pl) => (acc.length === 0 ? acc : clipPlane(acc, pl)), [...poly]);
}

interface Builder {
  readonly vertices: number[];
  readonly uvs: number[];
  readonly indices: number[];
}

/** 条带四边形裁到块内，按过渡母块分组成三角形网格（扇形展开）。 */
export function stripMeshes(quads: readonly StripQuad[], r: RectM): Map<string, MeshData> {
  const groups = new Map<string, Builder>();
  for (const q of quads) {
    const poly = clipToRect(q.pts, r);
    if (poly.length < 3) continue;
    const g = groups.get(q.key) ?? { vertices: [], uvs: [], indices: [] };
    groups.set(q.key, g);
    const base = g.vertices.length / 2;
    for (const p of poly) {
      g.vertices.push(p[0], p[1]);
      g.uvs.push(p[2], p[3]);
    }
    for (let k = 1; k < poly.length - 1; k += 1) g.indices.push(base, base + k, base + k + 1);
  }
  const out = new Map<string, MeshData>();
  for (const [key, g] of groups) {
    out.set(key, { vertices: new Float32Array(g.vertices), uvs: new Float32Array(g.uvs), indices: new Uint32Array(g.indices) });
  }
  return out;
}
