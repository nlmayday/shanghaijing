// 白盒地图的绘制：地表与米格、阻挡、玩法区域（L0–L3），地标立柱（L4）。全部按投影换算，单位米。
import { Container, Graphics, Matrix, TilingSprite, type Texture } from "pixi.js";
import type { WhiteboxMap, ZoneKind } from "../map";
import { worldCircleRadiiPx, worldToScreen, type WorldPoint } from "../projection";
import config from "../render-config.json";
import { ATLAS, projectionMatrix } from "./atlas-layout";
import { blockerSides, type Ring } from "./blocker-shape";
import type { Palette, PaletteKey } from "./palette";

const BLOCKER = config.blockers;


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

const flat3 = (pts: readonly WorldPoint[]): number[] =>
  pts.flatMap((p) => {
    const s = worldToScreen(p);
    return [s.sx, s.sy];
  });

/** 顶面：按“世界米 → 屏幕”的矩阵画在台高处；有石材贴图就平铺并染色、用多边形做遮罩，没有就平涂。 */
function blockerTop(ring: Ring, palette: Palette, stone: Texture | null): Container {
  const m = projectionMatrix();
  const top = new Container({ label: "blocker-top" });
  top.setFromMatrix(new Matrix(m.a, m.b, m.c, m.d, m.tx, m.ty - BLOCKER.heightM * config.metreHeightPx));
  const shape = new Graphics().poly(ring.flat());
  if (stone === null) {
    top.addChild(shape.fill({ color: palette.blocker }));
    return top;
  }
  const xs = ring.map((p) => p[0]);
  const ys = ring.map((p) => p[1]);
  const x0 = Math.min(...xs);
  const y0 = Math.min(...ys);
  const tile = new TilingSprite({ texture: stone, width: Math.max(...xs) - x0, height: Math.max(...ys) - y0 });
  tile.position.set(x0, y0);
  tile.tilePosition.set(-x0, -y0);
  tile.tileScale.set(ATLAS.tileMeters / stone.width);
  tile.tint = palette["blocker-top"];
  shape.fill({ color: 0xffffff });
  tile.mask = shape;
  top.addChild(shape, tile);
  return top;
}

/**
 * 阻挡画成矮石台（P2 画面验收：原来是平涂色块，看着像缺纹理）：脚下接触阴影、朝镜头的侧面（受光与背光两色）、
 * 抬高的顶面（地表图集的石材贴图染色，图集没到时平涂）、顶面描边。正式的岩石、崖壁美术到位后替换。
 */
export function drawBlockers(map: WhiteboxMap, palette: Palette, stone: Texture | null = null): Container {
  const node = new Container({ label: "blockers" });
  const shadow = new Graphics();
  const sides = new Graphics();
  const rims = new Graphics();
  const lift = BLOCKER.heightM;
  const grow = BLOCKER.shadowGrowM;
  for (const b of map.blockers) {
    shadow.poly(flat(b.polygon.map(([x, y]) => [x - grow, y - grow] as const))).fill({ color: palette["blocker-shadow"], alpha: BLOCKER.shadowAlpha });
    for (const s of blockerSides(b.polygon, lift)) sides.poly(flat3(s.points)).fill({ color: s.lit ? palette["blocker-side-lit"] : palette["blocker-side"] });
    rims.poly(flat3(b.polygon.map(([x, y]) => ({ x, y, z: lift })))).stroke({ width: 1, color: palette.outline, alpha: BLOCKER.rimAlpha });
  }
  node.addChild(shadow, sides, ...map.blockers.map((b) => blockerTop(b.polygon, palette, stone)), rims);
  return node;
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
