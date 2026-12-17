// 地图外沿的暗化渐变（w01 2026-12-17）：地表向外延伸一圈，再盖一圈由透明渐暗到底色的带，
// 地图边看上去是渐暗的地面，不露黑三角。纯计算在 edgeBands，画法在 drawMapEdge。
import { Graphics } from "pixi.js";
import { worldToScreen } from "../projection";

export interface RectM {
  readonly x0: number;
  readonly y0: number;
  readonly x1: number;
  readonly y1: number;
}

export interface EdgeBand {
  readonly inner: RectM;
  readonly outer: RectM;
  /** 这一圈底色的不透明度（0–1）。 */
  readonly alpha: number;
}

const grow = (w: number, h: number, d: number): RectM => ({ x0: -d, y0: -d, x1: w + d, y1: h + d });

/** 地图（宽 w、高 h 米）外一圈分 steps 圈，每圈宽 marginM ÷ steps；不透明度由里向外递增，最外一圈为 1。 */
export function edgeBands(w: number, h: number, o: { readonly marginM: number; readonly steps: number }): EdgeBand[] {
  if (!(o.marginM > 0) || !(o.steps >= 1)) return [];
  const step = o.marginM / o.steps;
  return Array.from({ length: o.steps }, (_, k) => ({ inner: grow(w, h, step * k), outer: grow(w, h, step * (k + 1)), alpha: (k + 1) / o.steps }));
}

const corners = (r: RectM): number[] =>
  [
    { x: r.x0, y: r.y0 },
    { x: r.x1, y: r.y0 },
    { x: r.x1, y: r.y1 },
    { x: r.x0, y: r.y1 },
  ].flatMap((p) => {
    const s = worldToScreen(p);
    return [s.sx, s.sy];
  });

/** 画外沿暗化带（屏幕坐标、贴地）：每圈是外框挖掉内框的环。 */
export function drawMapEdge(w: number, h: number, o: { readonly marginM: number; readonly steps: number }, color: number): Graphics {
  const g = new Graphics({ label: "map-edge" });
  for (const b of edgeBands(w, h, o)) g.poly(corners(b.outer)).fill({ color, alpha: b.alpha }).poly(corners(b.inner)).cut();
  return g;
}
