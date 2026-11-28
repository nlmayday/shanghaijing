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
  for (const z of map.zones) {
    const c = worldToScreen(z);
    const { rx, ry } = worldCircleRadiiPx(z.r);
    const color = palette[ZONE_COLOR[z.kind]];
    g.ellipse(c.sx, c.sy, rx, ry).fill({ color, alpha: 0.14 }).stroke({ width: 2, color, alpha: 0.7 });
  }
  return g;
}

/** 地标：底座菱形加一根立柱，脚底在地标坐标。 */
export function drawLandmark(heightM: number, palette: Palette): Container {
  const node = new Container();
  const base = new Graphics();
  base.poly(flat([[-1, -1], [1, -1], [1, 1], [-1, 1]])).fill({ color: palette.landmark, alpha: 0.5 });
  const top = worldToScreen({ x: 0, y: 0, z: heightM });
  const pillar = new Graphics();
  pillar.rect(-6, top.sy, 12, -top.sy).fill({ color: palette.landmark }).stroke({ width: 1, color: palette.outline, alpha: 0.4 });
  node.addChild(base, pillar);
  return node;
}
