// 白盒地图的绘制：地表与米格、阻挡、玩法区域（L0–L3），地标立柱（L4）。全部按投影换算，单位米。
import { Container, Graphics } from "pixi.js";
import type { WhiteboxMap, ZoneKind } from "../map";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import type { Palette, PaletteKey } from "./palette";

const GRID_STEP_M = 10;

const flat = (pts: readonly (readonly [number, number])[]): number[] =>
  pts.flatMap(([x, y]) => {
    const s = worldToScreen({ x, y });
    return [s.sx, s.sy];
  });

const ZONE_COLOR: Record<ZoneKind, PaletteKey> = {
  safe: "safe",
  spawn: "spawn",
  elite: "elite",
  boss: "boss",
  extract: "extract",
  portal: "portal",
};

export function drawGround(map: WhiteboxMap, palette: Palette): Graphics {
  const { width: w, height: h } = map.bounds;
  const g = new Graphics();
  g.poly(flat([[0, 0], [w, 0], [w, h], [0, h]])).fill({ color: palette.ground });
  for (let x = GRID_STEP_M; x < w; x += GRID_STEP_M) g.poly(flat([[x, 0], [x, h]]), false);
  for (let y = GRID_STEP_M; y < h; y += GRID_STEP_M) g.poly(flat([[0, y], [w, y]]), false);
  g.stroke({ width: 1, color: palette.grid, alpha: 0.8 });
  for (const b of map.blockers) g.poly(flat(b.polygon)).fill({ color: palette.blocker }).stroke({ width: 1, color: palette.outline, alpha: 0.25 });
  return g;
}

/** 玩法区域的调试色（安全区、刷怪带等）。画在调试层，可整体开关。 */
export function drawZones(map: WhiteboxMap, palette: Palette): Graphics {
  const g = new Graphics();
  for (const z of map.zones) {
    const c = worldToScreen(z);
    const { rx, ry } = worldCircleRadiiPx(z.r);
    const color = palette[ZONE_COLOR[z.kind]];
    g.ellipse(c.sx, c.sy, rx, ry).fill({ color, alpha: 0.14 }).stroke({ width: 2, color, alpha: 0.7 });
  }
  for (const z of map.zonePolygons) {
    const color = palette[ZONE_COLOR[z.kind]];
    g.poly(flat(z.polygon)).fill({ color, alpha: 0.14 }).stroke({ width: 2, color, alpha: 0.7 });
  }
  return g;
}

/** 地标占地半边长（米）：白盒里一律画成 2×2 米的方柱。 */
export const LANDMARK_HALF_M = 1;

/** 地标：等距方柱，脚底（占地中心）在原点。顶面菱形加朝镜头的两个侧面。 */
export function drawLandmark(heightM: number, palette: Palette): Container {
  const node = new Container();
  const h = LANDMARK_HALF_M;
  const lift = (pts: readonly (readonly [number, number])[], z: number): number[] =>
    pts.flatMap(([x, y]) => {
      const s = worldToScreen({ x, y, z });
      return [s.sx, s.sy];
    });
  const g = new Graphics();
  // 西南侧两个面朝镜头：x=-h 面（左）与 y=-h 面（右）
  g.poly([...lift([[-h, h], [-h, -h]], 0), ...lift([[-h, -h], [-h, h]], heightM)]).fill({ color: palette.landmark, alpha: 0.85 });
  g.poly([...lift([[-h, -h], [h, -h]], 0), ...lift([[h, -h], [-h, -h]], heightM)]).fill({ color: palette.landmark, alpha: 0.65 });
  g.poly(lift([[-h, -h], [h, -h], [h, h], [-h, h]], heightM)).fill({ color: palette.landmark });
  g.stroke({ width: 1, color: palette.outline, alpha: 0.35 });
  node.addChild(g);
  return node;
}
