// 地表图集地面来源（P1-C20，world-projection.md §4）：块容器带“世界米 → 屏幕”的仿射矩阵，
// 块内全部按米画：默认材质的平铺贴图铺满整块，再按铺贴顺序为每个相交的区域、路线盖一层该材质，
// 用边缘抖动过的形状做遮罩（营地与路边不是直边）。实现 ground.ts 的 GroundSource。
import { Container, Graphics, Matrix, TilingSprite, type Texture } from "pixi.js";
import type { BakedGround, BakedGroundArea, BakedGroundPath, PointMm } from "../predict/bake-types";
import { ATLAS, atlasTileRect, jitterRing, pathShapes, projectionMatrix, type Pt, type Tile } from "./atlas-layout";
import type { GroundChunkRect, GroundSource } from "./ground";

const MM_PER_M = 1000;
const TILE_SCALE = ATLAS.tileMeters / ATLAS.tilePx;

/** 材质名到贴图（每格切成一张可平铺的贴图）。 */
export type MaterialTextures = Readonly<Record<string, Texture>>;

interface Box {
  readonly x0: number;
  readonly y0: number;
  readonly x1: number;
  readonly y1: number;
}

function boxOf(points: readonly Pt[], pad: number): Box {
  const xs = points.map((p) => p[0]);
  const ys = points.map((p) => p[1]);
  return { x0: Math.min(...xs) - pad, y0: Math.min(...ys) - pad, x1: Math.max(...xs) + pad, y1: Math.max(...ys) + pad };
}

const overlaps = (a: Box, b: Box): boolean => a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1;
const metres = (pts: readonly PointMm[]): Pt[] => pts.map((p) => [p[0] / MM_PER_M, p[1] / MM_PER_M] as const);

/** 一层：铺满块的平铺贴图；贴图偏移按块的世界原点，相邻块接得上。 */
function layer(texture: Texture, r: GroundChunkRect): TilingSprite {
  const t = new TilingSprite({ texture, width: r.x1 - r.x0, height: r.y1 - r.y0 });
  t.position.set(r.x0, r.y0);
  t.tilePosition.set(-r.x0, -r.y0);
  t.tileScale.set(TILE_SCALE);
  return t;
}

/** 一个地表要素：外接框（米，含抖动余量）与画遮罩的函数。 */
interface Feature {
  readonly material: string;
  readonly box: Box;
  readonly draw: (g: Graphics) => void;
}

function areaFeature(a: BakedGroundArea, seed: number): Feature {
  const ring = jitterRing(metres(a.pointsMm), ATLAS.jitterStepM, ATLAS.jitterAmpM, seed);
  return { material: a.material, box: boxOf(ring, 0), draw: (g) => g.poly(ring.flat()).fill() };
}

function pathFeature(p: BakedGroundPath, seed: number): Feature {
  const shapes = pathShapes(p);
  const pad = p.widthMm / MM_PER_M / 2 + ATLAS.jitterAmpM;
  const draw = (g: Graphics): void => {
    for (const s of shapes) {
      if (s.kind === "circle") g.circle(s.x, s.y, s.r).fill();
      else g.poly(jitterRing(s.points, ATLAS.jitterStepM, ATLAS.jitterAmpM, seed).flat()).fill();
    }
  };
  return { material: p.material, box: boxOf(metres(p.pointsMm), pad), draw };
}

export function createAtlasGroundSource(textures: MaterialTextures, ground: BakedGround, seed: number): GroundSource {
  const fallback = textures[ground.defaultMaterial] ?? textures["grass"];
  const tex = (m: string): Texture | undefined => textures[m] ?? fallback;
  // 铺贴顺序：default 铺满，再依次盖 areas、paths。
  const features = [...ground.areas.map((a) => areaFeature(a, seed)), ...ground.paths.map((p) => pathFeature(p, seed))];
  const m = projectionMatrix();
  const matrix = new Matrix(m.a, m.b, m.c, m.d, m.tx, m.ty);

  return {
    drawChunk(r) {
      const node = new Container({ label: `ground-atlas-${r.cx}-${r.cy}` });
      node.setFromMatrix(matrix);
      const base = fallback === undefined ? null : layer(fallback, r);
      if (base) node.addChild(base);
      for (const f of features) {
        const t = tex(f.material);
        if (t === undefined || !overlaps(f.box, r)) continue;
        const mask = new Graphics();
        f.draw(mask);
        const over = layer(t, r);
        over.mask = mask;
        node.addChild(mask, over);
      }
      return node;
    },
  };
}

/** 把图集图片按材质切成可平铺的贴图（每格一张画布，平铺不串到邻格）。 */
export function sliceAtlas(image: CanvasImageSource, toTexture: (canvas: HTMLCanvasElement) => Texture): MaterialTextures {
  const out: Record<string, Texture> = {};
  for (const [material, tile] of Object.entries(ATLAS.materials)) {
    const r = atlasTileRect(tile as unknown as Tile);
    const canvas = document.createElement("canvas");
    canvas.width = r.w;
    canvas.height = r.h;
    canvas.getContext("2d")?.drawImage(image, r.x, r.y, r.w, r.h, 0, 0, r.w, r.h);
    out[material] = toTexture(canvas);
  }
  return out;
}
