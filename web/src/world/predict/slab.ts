// 一条墙边的保护带（服务端 server/internal/rules/geom/slab.go 的逐行移植）。全程 BigInt：
// 中间量（接触时间放大 2^30、投影的乘积）超过 2^53。BigInt 的 / 与 % 和 Go 一样向零截断。

/** 微米（位置）或毫米（墙边）的整数点。 */
export interface BPt {
  readonly x: bigint;
  readonly y: bigint;
}

/** 每毫米的微米数。 */
export const SLIDE_UNIT = 1000n;
/** 保护带尺度（微米），几何常数，与 geom.SlideSkin 一致。 */
export const SLIDE_SKIN = 1500n;
/** 接触时间的定点放大倍数 2^30。 */
export const SLIDE_Q = 1n << 30n;
/** 贴面容差（每单位 M）。 */
const SLIDE_TOL = 4n;

export const sub = (a: BPt, b: BPt): BPt => ({ x: a.x - b.x, y: a.y - b.y });
export const dot = (a: BPt, b: BPt): bigint => a.x * b.x + a.y * b.y;
const abs = (v: bigint): bigint => (v < 0n ? -v : v);
const bmax = (a: bigint, b: bigint): bigint => (a > b ? a : b);
export const bmin = (a: bigint, b: bigint): bigint => (a < b ? a : b);

/** ⌊n/d⌋，d ≠ 0。 */
function floorDiv(n: bigint, d: bigint): bigint {
  const q = n / d;
  return n % d !== 0n && n < 0n !== d < 0n ? q - 1n : q;
}

/** ⌊a·b/c⌋，0 ≤ a < c，b、c > 0。 */
const mulDiv = (a: bigint, b: bigint, c: bigint): bigint => (a * b) / c;

/** n/d：gs > 0 向上取整，gs < 0 向下取整，gs = 0 向零截断。 */
function outward(n: bigint, d: bigint, gs: bigint): bigint {
  if (gs > 0n) return -floorDiv(-n, d);
  if (gs < 0n) return floorDiv(n, d);
  return n / d;
}

/** A 在 B 之前（x 小，再 y 小）存放；面 0 v=+W，1 v=−W，2 u=−W（A 端），3 u=1000·|e|²+W（B 端）。 */
export interface Slab {
  readonly a: BPt;
  readonly e: BPt;
  readonly w: bigint;
  readonly cap: bigint;
  readonly l2: bigint;
  readonly tol: bigint;
}

export function newSlab(ax: bigint, ay: bigint, bx: bigint, by: bigint): Slab | null {
  const swap = bx < ax || (bx === ax && by < ay);
  const a: BPt = swap ? { x: bx, y: by } : { x: ax, y: ay };
  const b: BPt = swap ? { x: ax, y: ay } : { x: bx, y: by };
  const e = sub(b, a);
  if (e.x === 0n && e.y === 0n) return null;
  const m = bmax(abs(e.x), abs(e.y));
  const w = SLIDE_SKIN * m;
  return { a: { x: a.x * SLIDE_UNIT, y: a.y * SLIDE_UNIT }, e, w, cap: w, l2: SLIDE_UNIT * dot(e, e), tol: SLIDE_TOL * m };
}

/** 按 A 再按 B 排序（同时接触时的决胜）。 */
export function slabLess(s: Slab, o: Slab): boolean {
  if (s.a.x !== o.a.x || s.a.y !== o.a.y) return s.a.x < o.a.x || (s.a.x === o.a.x && s.a.y < o.a.y);
  return s.e.x < o.e.x || (s.e.x === o.e.x && s.e.y < o.e.y);
}

function vu(s: Slab, x: BPt): readonly [bigint, bigint] {
  const d = sub(x, s.a);
  return [s.e.x * d.y - s.e.y * d.x, s.e.x * d.x + s.e.y * d.y];
}

/** x 处四个面的值，离 0 不超过 tol 的取 0。 */
function faces(s: Slab, x: BPt): bigint[] {
  const [v, u] = vu(s, x);
  const g = [v - s.w, -v - s.w, -u - s.cap, u - s.l2 - s.cap];
  return g.map((gi) => (abs(gi) <= s.tol ? 0n : gi));
}

const allBelow = (g: readonly bigint[]): boolean => g.every((gi) => gi < 0n);

/** 已经站在带内：侧面收窄到自己离边的距离（可以沿边走、可以离开，不能更近）。 */
function fit(s: Slab, x: BPt): Slab {
  if (!allBelow(faces(s, x))) return s;
  const [v] = vu(s, x);
  return { ...s, w: abs(v) };
}

/** 面 i 每微米的梯度。 */
export function grad(s: Slab, i: number): BPt {
  switch (i) {
    case 0:
      return { x: -s.e.y, y: s.e.x };
    case 1:
      return { x: s.e.y, y: -s.e.x };
    case 2:
      return { x: -s.e.x, y: -s.e.y };
    default:
      return s.e;
  }
}

export const dg = (s: Slab, i: number, r: BPt): bigint => dot(grad(s, i), r);

export interface Contact {
  readonly t: bigint;
  readonly face: number;
}

/** p + t·r 最早进入开带的时刻 t = tf/2^30 ∈ [0,1) 与所过的面（Liang–Barsky；同时取面号小的）。 */
export function contact(s0: Slab, p: BPt, r: BPt): Contact | null {
  const s = fit(s0, p);
  const g = faces(s, p);
  let lo = 0n;
  let face = -1;
  let hi = SLIDE_Q;
  for (let i = 0; i < 4; i += 1) {
    const gi = g[i] as bigint;
    const di = dg(s, i, r);
    if (di === 0n) {
      if (gi >= 0n) return null;
    } else if (di < 0n) {
      if (gi < 0n) continue;
      if (gi >= -di) return null;
      const t = mulDiv(gi, SLIDE_Q, -di);
      if (face < 0 || t > lo) {
        lo = t;
        face = i;
      }
    } else {
      if (gi >= 0n) return null;
      if (-gi < di) hi = bmin(hi, mulDiv(-gi, SLIDE_Q, di));
    }
  }
  if (face < 0 || lo >= hi) return null;
  return { t: lo, face };
}

/** x 贴在面 i 上（fit 与取 0 之后该面为 0，其余 ≤ 0）。 */
export function touching(s: Slab, x: BPt, i: number): boolean {
  const g = faces(fit(s, x), x);
  return g[i] === 0n && g.every((gi) => gi <= 0n);
}

/** r 沿面 i 的分量（侧面沿边，端面垂直于边），取整向外、不进入面 i。 */
export function project(s: Slab, r: BPt, i: number): BPt {
  const f: BPt = i >= 2 ? { x: -s.e.y, y: s.e.x } : s.e;
  const q = dot(f, r);
  const n2 = dot(f, f);
  const gr = grad(s, i);
  if (abs(f.x) >= abs(f.y)) {
    const x = (q * f.x) / n2;
    return { x, y: outward(f.y * x, f.x, gr.y) };
  }
  const y = (q * f.y) / n2;
  return { x: outward(f.x * y, f.y, gr.x), y };
}
