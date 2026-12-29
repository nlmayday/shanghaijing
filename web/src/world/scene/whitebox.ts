// 白盒地图的绘制：地表与米格、阻挡、玩法区域（L0–L3），地标立柱（L4）。全部按投影换算，单位米。
import { Container, Graphics, Matrix, TilingSprite, type Texture } from "pixi.js";
import type { WhiteboxMap, ZoneKind } from "../map";
import { worldCircleRadiiPx, worldToScreen, type WorldPoint } from "../projection";
import config from "../render-config.json";
import { ATLAS, projectionMatrix } from "./atlas-layout";
import { blockerSides, type Ring } from "./blocker-shape";
import { cliffSegments, type CliffSegment } from "./cliff-segments";
import { drawnAnywhere } from "./blocker-style";
import { plateauLayers, type PlateauArt } from "./plateau";
import type { Palette, PaletteKey } from "./palette";

const BLOCKER = config.blockers;
/** 受光面崖面不染色（Pixi 的 tint 白色即原色）。 */
const NO_TINT = 0xffffff;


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

/** 阻挡用的美术：顶面贴图（图集的 rock 格）与崖面（三张轮换）。都没到时退回平涂与两色侧面。 */
export interface BlockerArt {
  readonly top: Texture | null;
  readonly cliffs: readonly Texture[];
  /** 崖顶草地与“草→岩石”过渡；没有就整块岩石。 */
  readonly plateau: PlateauArt | null;
  /** 台高（米）；不给用 blockers.heightM（山海城坊院是矮石台，blocker-style.ts）。 */
  readonly heightM?: number;
  /** 顶面一格贴图覆盖的米数；不给用 ATLAS.tileMeters。 */
  readonly topTileM?: number;
  /** 这块阻挡画不画（blocker-style.ts blockerDrawn）；不给时只不画摆件占地 prop:<件 id> 与隐形补缝 pfill_。 */
  readonly drawn?: (id: string) => boolean;
}

export const NO_BLOCKER_ART: BlockerArt = { top: null, cliffs: [], plateau: null };

/**
 * 一段崖面：局部坐标 u 沿边（米）、v 自台顶向下（米），矩阵把它映射到屏幕（竖直方向就是屏幕 y）。
 * 贴图高度缩放到台高，宽度一张覆盖 cliff.widthM 米，末段按剩余长度截取。
 */
function cliffFace(seg: CliffSegment, tex: Texture, tint: number, h: number): Container {
  const s0 = worldToScreen({ x: seg.a.x, y: seg.a.y, z: h });
  const s1 = worldToScreen({ x: seg.b.x, y: seg.b.y, z: h });
  const face = new Container({ label: "cliff" });
  face.setFromMatrix(new Matrix((s1.sx - s0.sx) / seg.lengthM, (s1.sy - s0.sy) / seg.lengthM, 0, config.metreHeightPx, s0.sx, s0.sy));
  const tile = new TilingSprite({ texture: tex, width: seg.lengthM, height: h });
  tile.tileScale.set(BLOCKER.cliff.widthM / tex.width, h / tex.height);
  tile.tint = tint;
  face.addChild(tile);
  return face;
}

/** 顶面：按“世界米 → 屏幕”的矩阵画在台高处；有岩石贴图就平铺并染色、用多边形做遮罩，没有就平涂。 */
function blockerTop(ring: Ring, palette: Palette, stone: Texture | null, plateau: PlateauArt | null, lift: number, tileM: number): Container {
  const m = projectionMatrix();
  const top = new Container({ label: "blocker-top" });
  top.setFromMatrix(new Matrix(m.a, m.b, m.c, m.d, m.tx, m.ty - lift * config.metreHeightPx));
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
  tile.tileScale.set(tileM / stone.width);
  // 岩石贴图本身就是成品色，不再像早先的石板那样染色压暗。
  tile.tint = NO_TINT;
  shape.fill({ color: 0xffffff });
  tile.mask = shape;
  top.addChild(shape, tile);
  if (plateau !== null) top.addChild(plateauLayers(ring, plateau, palette["plateau-grass"]));
  return top;
}

/**
 * 阻挡画成岩台：脚下接触阴影、朝镜头的侧面（崖面贴图轮换；没到时受光与背光两色平涂）、
 * 抬高的顶面（地表图集的岩石贴图染色，图集没到时平涂）、顶面描边。
 */
export function drawBlockers(map: WhiteboxMap, palette: Palette, art: BlockerArt = NO_BLOCKER_ART): Container {
  const node = new Container({ label: "blockers" });
  const shadow = new Graphics();
  const sides = new Graphics();
  const cliffs = new Container({ label: "cliffs" });
  const rims = new Graphics();
  const lift = art.heightM ?? BLOCKER.heightM;
  const grow = BLOCKER.shadowGrowM;
  const shown = map.blockers.filter((b) => (art.drawn ?? drawnAnywhere)(b.id));
  shown.forEach((b, i) => {
    shadow.poly(flat(b.polygon.map(([x, y]) => [x - grow, y - grow] as const))).fill({ color: palette["blocker-shadow"], alpha: BLOCKER.shadowAlpha });
    if (art.cliffs.length > 0) {
      for (const seg of cliffSegments(b.polygon, { widthM: BLOCKER.cliff.widthM, variants: art.cliffs.length, seed: BLOCKER.cliff.seed + i })) {
        const tex = art.cliffs[seg.variant];
        if (tex !== undefined) cliffs.addChild(cliffFace(seg, tex, seg.lit ? NO_TINT : palette["cliff-shade"], lift));
      }
    } else {
      for (const s of blockerSides(b.polygon, lift)) sides.poly(flat3(s.points)).fill({ color: s.lit ? palette["blocker-side-lit"] : palette["blocker-side"] });
    }
    rims.poly(flat3(b.polygon.map(([x, y]) => ({ x, y, z: lift })))).stroke({ width: 1, color: palette.outline, alpha: BLOCKER.rimAlpha });
  });
  node.addChild(shadow, sides, cliffs, ...shown.map((b) => blockerTop(b.polygon, palette, art.top, art.plateau, lift, art.topTileM ?? ATLAS.tileMeters)), rims);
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

/** 地点圈的颜色：精英点用风险色（危险提示），妖王场地、出口照区域色（总指挥 2026-12-29）。 */
export const SITE_COLOR: Record<"elite" | "boss" | "portal", PaletteKey> = { elite: "site-elite", boss: "boss", portal: "portal" };

/**
 * 地点圈（P2-C14）：精英点、妖王场地、区域出口在地面常显的圈，画在单位下面；妖王场地加一道内圈。
 * 与 drawZones（调试色，可整体关掉）不同，这一层给玩家看，不随调试开关。
 */
export function drawSites(map: WhiteboxMap, palette: Palette): Graphics {
  const g = new Graphics();
  for (const s of map.sites ?? []) {
    const style = config.sites[s.kind];
    const c = worldToScreen(s);
    const color = palette[SITE_COLOR[s.kind]];
    const { rx, ry } = worldCircleRadiiPx(s.r);
    g.ellipse(c.sx, c.sy, rx, ry).fill({ color, alpha: style.fillAlpha }).stroke({ width: style.strokePx, color, alpha: style.strokeAlpha });
    if (style.innerRatio > 0) g.ellipse(c.sx, c.sy, rx * style.innerRatio, ry * style.innerRatio).stroke({ width: style.strokePx, color, alpha: style.strokeAlpha });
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
