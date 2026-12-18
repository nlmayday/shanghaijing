// 方向行走的一条腿（服务端 world/move：vec.go 的 unitVector、legDen，move.go 的 atUM、scaleUM、slide）。
// 腿 = 起点（整毫米）+ 整数方向向量 + 已走距离（微米）+ 贴墙滑造成的偏离（微米）。每帧位置都从腿起点
// 重新算，不逐帧累加，取整与服务端相同，所以每帧喂给 slide 的 from、to 与服务端同法得出。
import type { BakedMap, Edge } from "./bake-types";
import { slide, type IntPt } from "./slide";

const UM_PER_MM = 1000;
const UNIT_SCALE = 1 << 24;
const MDEG_PER_RAD = 180_000 / Math.PI;
/** |v|² 不超过它时腿长按微米精确算（vec.go exactLenMax2）。 */
const EXACT_LEN_MAX2 = 9_000_000_000_000n;
/** 取墙边的范围再外扩：保护带 1 毫米 + 取整 2 毫米（move.go nearBox）。 */
const NEAR_MARGIN_MM = 3;

/** Go 的 math.Round：四舍五入，.5 远离零。 */
const roundHalfAway = (v: number): number => Math.sign(v) * Math.round(Math.abs(v));

/** 角度（千分度，0 朝东、逆时针）的整数方向向量，长约 2^24。 */
export function unitVector(angleMdeg: number): IntPt {
  const r = angleMdeg / MDEG_PER_RAD;
  return { x: roundHalfAway(Math.cos(r) * UNIT_SCALE) || 0, y: roundHalfAway(Math.sin(r) * UNIT_SCALE) || 0 };
}

function isqrtRound(n: bigint): bigint {
  if (n <= 0n) return 0n;
  let x = BigInt(Math.floor(Math.sqrt(Number(n))));
  while (x * x > n) x -= 1n;
  while ((x + 1n) * (x + 1n) <= n) x += 1n;
  return n - x * x > x ? x + 1n : x;
}

/** 腿长（微米），位置的分母。 */
export function legDen(v: IntPt): number {
  const n = BigInt(v.x) * BigInt(v.x) + BigInt(v.y) * BigInt(v.y);
  const um = BigInt(UM_PER_MM);
  return Number(n <= EXACT_LEN_MAX2 ? isqrtRound(n * um * um) : isqrtRound(n) * um);
}

/** a/b 四舍五入（.5 远离零），b > 0。 */
function roundDivB(a: bigint, b: bigint): bigint {
  const neg = a < 0n;
  const m = neg ? -a : a;
  const r = m % b;
  const q = r >= b - r ? m / b + 1n : m / b;
  return neg ? -q : q;
}

/** v × dist / den 的微米值（v × dist / den 是毫米），四舍五入。 */
export function scaleUM(v: number, dist: number, den: number): number {
  const n = BigInt(v) * BigInt(dist);
  const d = BigInt(den);
  const um = BigInt(UM_PER_MM);
  return Number((n / d) * um + roundDivB((n % d) * um, d));
}

/** 微米换整毫米，每轴四舍五入（.5 远离零；geom.ToMM）。 */
export function toMM(p: IntPt): IntPt {
  const r = (v: number): number => Number(roundDivB(BigInt(v), BigInt(UM_PER_MM)));
  return { x: r(p.x), y: r(p.y) };
}

export interface Leg {
  readonly start: IntPt; // 整毫米
  readonly vec: IntPt;
  readonly den: number;
  readonly dist: number; // 微米
  readonly off: IntPt; // 微米
}

/** 从整毫米点 startMm 朝 angleMdeg 起一条新腿。 */
export function startLeg(startMm: IntPt, angleMdeg: number): Leg {
  const vec = unitVector(angleMdeg);
  return { start: startMm, vec, den: legDen(vec), dist: 0, off: { x: 0, y: 0 } };
}

/** 腿上 dist 处加偏离，微米。 */
export function legPosUM(leg: Leg, dist: number): IntPt {
  return {
    x: leg.start.x * UM_PER_MM + scaleUM(leg.vec.x, dist, leg.den) + leg.off.x,
    y: leg.start.y * UM_PER_MM + scaleUM(leg.vec.y, dist, leg.den) + leg.off.y,
  };
}

const floorMM = (um: number): number => Math.floor(um / UM_PER_MM);

/** 外框与 lo–hi 相交的阻挡边（与 mapdata.WallsNear 同一判定；多给的远边不影响结果）。 */
export function wallsNear(map: BakedMap, a: IntPt, b: IntPt): Edge[] {
  // 贴墙滑会拐到墙的方向上走、离开直线 a–b 的外框，但总路程不超过 |b − a|，所以取以 a 为中心、半边长 |dx|+|dy| 的方框
  // （服务端 bcb5bc65 nearBox）。原先只取 a–b 外框，沿 w01 西崖东面往南滑过内折点 (18.9, 79.4) 米时看不到下一段墙，进了崖。
  const reach = Math.abs(b.x - a.x) + Math.abs(b.y - a.y);
  const lo = { x: floorMM(a.x - reach) - NEAR_MARGIN_MM, y: floorMM(a.y - reach) - NEAR_MARGIN_MM };
  const hi = { x: floorMM(a.x + reach) + 1 + NEAR_MARGIN_MM, y: floorMM(a.y + reach) + 1 + NEAR_MARGIN_MM };
  const out: Edge[] = [];
  for (const bk of map.blockers) {
    if (bk.maxX < lo.x || bk.minX > hi.x || bk.maxY < lo.y || bk.minY > hi.y) continue;
    for (const e of bk.edges) {
      const [x1, y1, x2, y2] = e;
      if (Math.max(x1, x2) < lo.x || Math.min(x1, x2) > hi.x || Math.max(y1, y2) < lo.y || Math.min(y1, y2) > hi.y) continue;
      out.push(e);
    }
  }
  return out;
}

export interface LegStep {
  /** 走完这一步的腿；被完全挡住（正撞、内角）为 null，与服务端一样结束这次行走。 */
  readonly leg: Leg | null;
  /** 新位置，微米。 */
  readonly posUM: IntPt;
}

/** 腿上再走 adv 微米（move.go slide）：经 slide 贴墙，偏离记在 off 里，下一步仍从腿起点算。 */
export function advanceLeg(map: BakedMap, leg: Leg, adv: number): LegStep {
  const from = legPosUM(leg, leg.dist);
  if (adv <= 0) return { leg, posUM: from };
  const d = leg.dist + adv;
  const full = legPosUM(leg, d);
  const size: IntPt = { x: map.widthMm, y: map.heightMm };
  const next = slide(from, full, size, wallsNear(map, from, full));
  if (next.x === from.x && next.y === from.y) return { leg: null, posUM: from };
  if (next.x === full.x && next.y === full.y) return { leg: { ...leg, dist: d }, posUM: next };
  const onLeg = legPosUM({ ...leg, off: { x: 0, y: 0 } }, d);
  return { leg: { ...leg, dist: d, off: { x: next.x - onLeg.x, y: next.y - onLeg.y } }, posUM: next };
}
