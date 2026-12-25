// 预警区域的边缘形状（P2-C15，04_ux/02 §10：毒域、火域、治疗区域不只靠颜色区分）。
// 按服务端下发的表现键（WarningShape.cue_id，键名经后端登记，DEC-153）选边缘：毒是断开的波浪虚线、
// 火是向外的锯齿、治疗是点线，其余实线。只改轮廓画法，不改形状与尺寸（命中范围与画出的范围一致）。
import config from "./telegraph-edge-config.json";
import { TELEGRAPH_ZONES } from "../fx/default-fx";

export type ZoneEdge = "solid" | "poison" | "fire" | "heal";

const ZONE_PREFIX = "fx_telegraph_zone_";

export function zoneEdgeOf(cueId: string): ZoneEdge {
  if (!cueId.startsWith(ZONE_PREFIX)) return "solid";
  const name = cueId.slice(ZONE_PREFIX.length);
  return TELEGRAPH_ZONES.find((z) => z === name) ?? "solid";
}

export interface ScreenPt {
  readonly sx: number;
  readonly sy: number;
}

export interface EdgeStrokes {
  readonly paths: readonly { readonly points: readonly ScreenPt[]; readonly closed: boolean }[];
  readonly dots: readonly ScreenPt[];
}

interface Edge {
  readonly a: ScreenPt;
  readonly ux: number;
  readonly uy: number;
  /** 朝外的单位法线。 */
  readonly nx: number;
  readonly ny: number;
  readonly len: number;
  /** 本边起点在周长上的位置。 */
  readonly start: number;
}

function edgesOf(points: readonly ScreenPt[]): readonly Edge[] {
  let area = 0;
  points.forEach((p, i) => {
    const q = points[(i + 1) % points.length]!;
    area += p.sx * q.sy - q.sx * p.sy;
  });
  const out = area >= 0 ? 1 : -1;
  let start = 0;
  return points.flatMap((a, i) => {
    const b = points[(i + 1) % points.length]!;
    const len = Math.hypot(b.sx - a.sx, b.sy - a.sy);
    if (len === 0) return [];
    const ux = (b.sx - a.sx) / len;
    const uy = (b.sy - a.sy) / len;
    const e: Edge = { a, ux, uy, nx: uy * out, ny: -ux * out, len, start };
    start += len;
    return [e];
  });
}

/** 周长位置 s 处的点，沿外法线偏移 off 像素。 */
function at(edges: readonly Edge[], s: number, off: number): ScreenPt {
  const e = edges.find((x) => s < x.start + x.len) ?? edges[edges.length - 1]!;
  const t = Math.min(e.len, Math.max(0, s - e.start));
  return { sx: e.a.sx + e.ux * t + e.nx * off, sy: e.a.sy + e.uy * t + e.ny * off };
}

const perimeterOf = (edges: readonly Edge[]): number => edges.reduce((n, e) => n + e.len, 0);

/** 波浪采样步长（像素）。 */
const WAVE_STEP_PX = 3;

function poison(edges: readonly Edge[]): EdgeStrokes {
  const total = perimeterOf(edges);
  const paths: { points: ScreenPt[]; closed: boolean }[] = [];
  for (let s0 = 0; s0 < total; s0 += config.dashPx + config.gapPx) {
    const end = Math.min(total, s0 + config.dashPx);
    const points: ScreenPt[] = [];
    for (let s = s0; s <= end; s += WAVE_STEP_PX) points.push(at(edges, s, config.waveAmplitudePx * Math.sin((s / config.waveLengthPx) * Math.PI * 2)));
    if (points.length > 1) paths.push({ points, closed: false });
  }
  return { paths, dots: [] };
}

function fire(edges: readonly Edge[]): EdgeStrokes {
  const points: ScreenPt[] = [];
  for (const e of edges) {
    const n = Math.max(1, Math.round(e.len / config.toothPx));
    const step = e.len / n;
    for (let i = 0; i < n; i += 1) {
      points.push(at(edges, e.start + i * step, 0));
      points.push(at(edges, e.start + (i + 0.5) * step, config.toothHeightPx));
    }
  }
  return { paths: [{ points, closed: true }], dots: [] };
}

function heal(edges: readonly Edge[]): EdgeStrokes {
  const count = Math.floor(perimeterOf(edges) / config.dotSpacingPx);
  return { paths: [], dots: Array.from({ length: count }, (_, i) => at(edges, i * config.dotSpacingPx, 0)) };
}

/** 闭合轮廓按边缘类型拆成要画的折线与圆点。 */
export function edgeStrokes(points: readonly ScreenPt[], edge: ZoneEdge): EdgeStrokes {
  if (edge === "solid" || points.length < 3) return { paths: [{ points, closed: true }], dots: [] };
  const edges = edgesOf(points);
  if (edge === "poison") return poison(edges);
  return edge === "fire" ? fire(edges) : heal(edges);
}
