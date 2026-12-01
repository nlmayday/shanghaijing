// 路线带的外轮廓与多边形工具（P1-C19）。纯计算，不碰 PixiJS。
// 路线带 = 中线向两侧各偏移半宽：折点外侧圆角、内侧斜接，两头半圆端帽，得到一个闭合多边形。
// 整条带一个轮廓，边缘抖动与过渡条带都沿它走，不再是“每段四边形各自抖动”拼出来的锯齿。
import type { BakedGroundPath } from "../predict/bake-types";
import type { Pt } from "./atlas-layout";

const MM_PER_M = 1000;
const EPS = 1e-12;

/** 圆心 c、半径 r，从角 from 转 sweep（有符号，弧度）的弧上的点，含两端。 */
function arcPoints(c: Pt, from: number, sweep: number, r: number, step: number): Pt[] {
  const n = Math.max(1, Math.ceil(Math.abs(sweep) / step));
  const out: Pt[] = [];
  for (let k = 0; k <= n; k += 1) {
    const a = from + (sweep * k) / n;
    out.push([c[0] + Math.cos(a) * r, c[1] + Math.sin(a) * r]);
  }
  return out;
}

/** 线段 a→b 的左法向（单位向量）。 */
function leftNormal(a: Pt, b: Pt): Pt {
  const len = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
  return [-(b[1] - a[1]) / len, (b[0] - a[0]) / len];
}

const wrapAngle = (a: number): number => Math.atan2(Math.sin(a), Math.cos(a));

/** 折点 p 处左侧的偏移点：左侧是外侧（右转）时画圆角，内侧时斜接。 */
function joinLeft(p: Pt, n0: Pt, n1: Pt, half: number, step: number): Pt[] {
  const turn = n0[0] * n1[1] - n0[1] * n1[0];
  if (Math.abs(turn) < EPS) return [[p[0] + n0[0] * half, p[1] + n0[1] * half]];
  if (turn < 0) {
    const a0 = Math.atan2(n0[1], n0[0]);
    return arcPoints(p, a0, wrapAngle(Math.atan2(n1[1], n1[0]) - a0), half, step);
  }
  const mx = n0[0] + n1[0];
  const my = n0[1] + n1[1];
  const ml = Math.hypot(mx, my);
  const k = half / ((mx / ml) * n0[0] + (my / ml) * n0[1]);
  return [[p[0] + (mx / ml) * k, p[1] + (my / ml) * k]];
}

/** 折线左侧的偏移线（从头到尾）。 */
function offsetLeft(pts: readonly Pt[], half: number, step: number): Pt[] {
  const out: Pt[] = [];
  const first = leftNormal(pts[0] as Pt, pts[1] as Pt);
  out.push([(pts[0] as Pt)[0] + first[0] * half, (pts[0] as Pt)[1] + first[1] * half]);
  for (let i = 1; i < pts.length - 1; i += 1) {
    const p = pts[i] as Pt;
    out.push(...joinLeft(p, leftNormal(pts[i - 1] as Pt, p), leftNormal(p, pts[i + 1] as Pt), half, step));
  }
  const last = pts[pts.length - 1] as Pt;
  const nl = leftNormal(pts[pts.length - 2] as Pt, last);
  out.push([last[0] + nl[0] * half, last[1] + nl[1] * half]);
  return out;
}

/** 终点 end 处的半圆端帽（从左侧顺时针转到右侧），不含两端点。 */
function cap(prev: Pt, end: Pt, half: number, step: number): Pt[] {
  const n = leftNormal(prev, end);
  return arcPoints(end, Math.atan2(n[1], n[0]), -Math.PI, half, step).slice(1, -1);
}

/** 去掉相邻重复点（零长度段）。 */
function dedupe(pts: readonly Pt[]): Pt[] {
  return pts.filter((p, i) => i === 0 || Math.hypot(p[0] - (pts[i - 1] as Pt)[0], p[1] - (pts[i - 1] as Pt)[1]) > EPS);
}

/** 路线带的闭合外轮廓（米）。arcStep 是圆角与端帽的分段角（弧度）。 */
export function pathOutline(path: BakedGroundPath, arcStep: number): Pt[] {
  const half = path.widthMm / MM_PER_M / 2;
  const pts = dedupe(path.pointsMm.map((p) => [p[0] / MM_PER_M, p[1] / MM_PER_M] as const));
  if (pts.length === 0) return [];
  if (pts.length === 1) return arcPoints(pts[0] as Pt, 0, 2 * Math.PI, half, arcStep).slice(0, -1);
  const back = [...pts].reverse();
  return [
    ...offsetLeft(pts, half, arcStep),
    ...cap(pts[pts.length - 2] as Pt, pts[pts.length - 1] as Pt, half, arcStep),
    ...offsetLeft(back, half, arcStep),
    ...cap(back[back.length - 2] as Pt, back[back.length - 1] as Pt, half, arcStep),
  ];
}

/** 有符号面积：逆时针（x 右 y 上）为正。 */
export function signedArea(ring: readonly Pt[]): number {
  let s = 0;
  for (let i = 0; i < ring.length; i += 1) {
    const a = ring[i] as Pt;
    const b = ring[(i + 1) % ring.length] as Pt;
    s += a[0] * b[1] - b[0] * a[1];
  }
  return s / 2;
}

/** 射线法判断点是否在多边形内。 */
export function pointInRing(p: Pt, ring: readonly Pt[]): boolean {
  let inside = false;
  for (let i = 0, j = ring.length - 1; i < ring.length; j = i, i += 1) {
    const a = ring[i] as Pt;
    const b = ring[j] as Pt;
    if (a[1] > p[1] !== b[1] > p[1] && p[0] < ((b[0] - a[0]) * (p[1] - a[1])) / (b[1] - a[1]) + a[0]) inside = !inside;
  }
  return inside;
}
