// 原型用的寻路网格：按格子中心是否落在阻挡多边形里标记，A* 八方向（不切角），再按视线拉直。
// 只为 P0 手感验证；P1 起路径由服务端校验（05_technology/01 §8.1）。
import { pointInPolygon, type WhiteboxMap } from "../map";
import { MinHeap } from "./heap";

export interface NavGrid {
  readonly cell: number;
  readonly cols: number;
  readonly rows: number;
  /** 世界坐标是否可走（边界内且不在任何阻挡里），用精确多边形判断。 */
  walkable(x: number, y: number): boolean;
  /** 从 a 到 b 的路径点（不含起点）；找不到返回 null。 */
  findPath(a: { x: number; y: number }, b: { x: number; y: number }, extraBlocked?: (x: number, y: number) => boolean): { x: number; y: number }[] | null;
}

const LOS_STEP_M = 0.25;
const DIRS: readonly [number, number, number][] = [
  [1, 0, 1], [-1, 0, 1], [0, 1, 1], [0, -1, 1],
  [1, 1, Math.SQRT2], [1, -1, Math.SQRT2], [-1, 1, Math.SQRT2], [-1, -1, Math.SQRT2],
];

export function buildNavGrid(map: WhiteboxMap, cell: number): NavGrid {
  const { width, height } = map.bounds;
  const cols = Math.ceil(width / cell);
  const rows = Math.ceil(height / cell);
  const walkable = (x: number, y: number): boolean =>
    x >= 0 && y >= 0 && x <= width && y <= height && !map.blockers.some((b) => pointInPolygon(x, y, b.polygon));
  const open = new Uint8Array(cols * rows);
  for (let r = 0; r < rows; r += 1) for (let c = 0; c < cols; c += 1) open[r * cols + c] = walkable((c + 0.5) * cell, (r + 0.5) * cell) ? 1 : 0;

  const cellOf = (x: number, y: number): [number, number] => [
    Math.min(cols - 1, Math.max(0, Math.floor(x / cell))),
    Math.min(rows - 1, Math.max(0, Math.floor(y / cell))),
  ];
  const center = (c: number, r: number) => ({ x: (c + 0.5) * cell, y: (r + 0.5) * cell });

  const lineClear = (a: { x: number; y: number }, b: { x: number; y: number }, extra: (x: number, y: number) => boolean): boolean => {
    const steps = Math.max(1, Math.ceil(Math.hypot(b.x - a.x, b.y - a.y) / LOS_STEP_M));
    for (let i = 1; i <= steps; i += 1) {
      const x = a.x + ((b.x - a.x) * i) / steps;
      const y = a.y + ((b.y - a.y) * i) / steps;
      if (!walkable(x, y) || extra(x, y)) return false;
    }
    return true;
  };

  const astar = (start: [number, number], goal: [number, number], extra: (x: number, y: number) => boolean): number[] | null => {
    const n = cols * rows;
    const g = new Float64Array(n).fill(Infinity);
    const came = new Int32Array(n).fill(-1);
    const closed = new Uint8Array(n);
    const s = start[1] * cols + start[0];
    const t = goal[1] * cols + goal[0];
    const h = (i: number) => Math.hypot((i % cols) - goal[0], Math.floor(i / cols) - goal[1]);
    const heap = new MinHeap();
    heap.push(s, h(s));
    g[s] = 0;
    const passable = (c: number, r: number) => {
      if (c < 0 || r < 0 || c >= cols || r >= rows || !open[r * cols + c]) return false;
      const p = center(c, r);
      return !extra(p.x, p.y);
    };
    while (heap.size > 0) {
      const cur = heap.pop() ?? 0;
      if (cur === t) break;
      if (closed[cur]) continue;
      closed[cur] = 1;
      const cc = cur % cols;
      const cr = Math.floor(cur / cols);
      for (const [dc, dr, cost] of DIRS) {
        const nc = cc + dc;
        const nr = cr + dr;
        if (!passable(nc, nr)) continue;
        if (dc !== 0 && dr !== 0 && (!passable(cc + dc, cr) || !passable(cc, cr + dr))) continue;
        const ni = nr * cols + nc;
        const ng = (g[cur] ?? 0) + cost;
        if (ng < (g[ni] ?? Infinity)) {
          g[ni] = ng;
          came[ni] = cur;
          heap.push(ni, ng + h(ni));
        }
      }
    }
    if (s !== t && came[t] === -1) return null;
    const cells: number[] = [];
    for (let i = t; i !== s && i !== -1; i = came[i] ?? -1) cells.unshift(i);
    return cells;
  };

  return {
    cell,
    cols,
    rows,
    walkable,
    findPath(a, b, extra = () => false) {
      if (!walkable(b.x, b.y) || extra(b.x, b.y)) return null;
      if (lineClear(a, b, extra)) return [{ x: b.x, y: b.y }];
      const cells = astar(cellOf(a.x, a.y), cellOf(b.x, b.y), extra);
      if (!cells) return null;
      const raw = [...cells.map((i) => center(i % cols, Math.floor(i / cols))), { x: b.x, y: b.y }];
      // 视线拉直：从当前点出发，尽量直接连到更远的路径点。
      const out: { x: number; y: number }[] = [];
      let from = a;
      let i = 0;
      while (i < raw.length) {
        let j = raw.length - 1;
        while (j > i && !lineClear(from, raw[j] ?? from, extra)) j -= 1;
        const next = raw[j] ?? from;
        out.push(next);
        from = next;
        i = j + 1;
      }
      return out;
    },
  };
}
