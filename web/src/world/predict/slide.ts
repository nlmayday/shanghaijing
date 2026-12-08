// 贴墙滑（沿墙投影，总指挥 2026-12-08 裁决 B）：服务端 server/internal/rules/geom/slide.go 的逐行移植，
// 结果逐位一致（向量 server/internal/rules/geom/testdata/slide_vectors.json）。
// 位置是微米，墙边与地图尺寸是整毫米。每条阻挡边和四条地图边各一条 1.5 毫米保护带；
// 剩余位移进入的第一条带在接触点停下，余下的位移投影到所碰面上、同一步内用完；
// 投影进入本步早先仍贴着的面即内角，停；一步最多 4 次接触。
import type { Edge } from "./bake-types";
import { contact, dg, newSlab, project, slabLess, touching, SLIDE_Q, type BPt, type Slab } from "./slab";

/** 整数点：位置是微米，地图尺寸与墙边是整毫米。数值都在 2^53 以内。 */
export interface IntPt {
  readonly x: number;
  readonly y: number;
}

/** 一步内最多处理的接触次数（geom.SlideMaxContacts）。 */
export const SLIDE_MAX_CONTACTS = 4;

interface Hit {
  readonly s: Slab;
  readonly face: number;
  readonly t: bigint;
}

function borders(size: IntPt): Edge[] {
  const { x: w, y: h } = size;
  return [
    [0, 0, w, 0],
    [w, 0, w, h],
    [0, h, w, h],
    [0, 0, 0, h],
  ];
}

/** p + t·r 最早的接触：时间最小，同时的取边小的（slabLess）。 */
function firstContact(p: BPt, r: BPt, edges: readonly Edge[]): Hit | null {
  let best: Hit | null = null;
  for (const [ax, ay, bx, by] of edges) {
    const s = newSlab(BigInt(ax), BigInt(ay), BigInt(bx), BigInt(by));
    if (s === null) continue;
    const c = contact(s, p, r);
    if (c !== null && (best === null || c.t < best.t || (c.t === best.t && slabLess(s, best.s)))) best = { s, face: c.face, t: c.t };
  }
  return best;
}

/**
 * 方向行走的一步：从 from 朝 to（微米），地图 size（毫米），阻挡边 walls（毫米，顺序与方向不影响结果，
 * 远处多给的边也不影响）。一步不超过 20 米。
 */
export function slide(from: IntPt, to: IntPt, size: IntPt, walls: readonly Edge[]): IntPt {
  const edges = [...walls, ...borders(size)];
  let p: BPt = { x: BigInt(from.x), y: BigInt(from.y) };
  let r: BPt = { x: BigInt(to.x - from.x), y: BigInt(to.y - from.y) };
  const hits: Hit[] = [];
  for (let n = 0; r.x !== 0n || r.y !== 0n; n += 1) {
    const h = firstContact(p, r, edges);
    if (h === null) return { x: Number(p.x + r.x), y: Number(p.y + r.y) };
    const step: BPt = { x: (r.x * h.t) / SLIDE_Q, y: (r.y * h.t) / SLIDE_Q };
    p = { x: p.x + step.x, y: p.y + step.y };
    r = { x: r.x - step.x, y: r.y - step.y };
    if (n === SLIDE_MAX_CONTACTS - 1) break;
    const rt = project(h.s, r, h.face);
    const here = p;
    if (hits.some((e) => touching(e.s, here, e.face) && dg(e.s, e.face, rt) < 0n)) break;
    hits.push(h);
    r = rt;
  }
  return { x: Number(p.x), y: Number(p.y) };
}
