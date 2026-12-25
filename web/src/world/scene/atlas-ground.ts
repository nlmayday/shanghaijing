// 地表图集地面来源（P1-C20，world-projection.md §4）：块容器带“世界米 → 屏幕”的仿射矩阵，
// 块内全部按米画：默认材质的平铺贴图铺满整块，再按铺贴顺序为每个相交的区域、路线盖一层该材质，
// 用边缘抖动过的外轮廓做遮罩。实现 ground.ts 的 GroundSource。
// P1-C19：路线先求整条带的外轮廓再整体抖动（不再每段各自抖动成锯齿）；所有铺满层画完后，
// 沿每个要素的外轮廓铺一圈过渡条带（P1-E06 过渡母块，两头渐隐），把硬边盖成自然过渡。
import { Container, Graphics, Matrix, MeshSimple, TilingSprite, type Texture } from "pixi.js";
import type { BakedGround } from "../predict/bake-types";
import { ATLAS, atlasTileRect, cellPxOf, jitterRing, projectionMatrix, tileMetersOf, tintOf, type AtlasSpec, type Pt, type Tile } from "./atlas-layout";
import type { GroundChunkRect, GroundSource } from "./ground";
import { pathOutline } from "./ground-outline";
import { insetRing, materialOutside, nearOrInside, stripMeshes, stripQuads, type StripQuad } from "./ground-strip";
import { edgeCrop, stripHalfWidthM, transitionKey } from "./ground-transition";

const MM_PER_M = 1000;
const EDGE = ATLAS.edge;
const DEG = Math.PI / 180;

/** 材质名到贴图（每格切成一张可平铺的贴图）；过渡贴图的键是 transitionKey(A, B)。 */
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

/** 一层：铺满块的平铺贴图；贴图偏移按块的世界原点，相邻块接得上。 */
function layer(texture: Texture, r: GroundChunkRect, metres: number): TilingSprite {
  const t = new TilingSprite({ texture, width: r.x1 - r.x0, height: r.y1 - r.y0 });
  t.position.set(r.x0, r.y0);
  t.tilePosition.set(-r.x0, -r.y0);
  // 一格贴图覆盖 metres 米（按材质，tileMetersOf）；按贴图实际宽度算比例（图集可能被素材管线缩放过）。
  t.tileScale.set(metres / texture.width);
  return t;
}

/** 一个地表要素：材质、抖动后的外轮廓（米）、外接框，以及沿轮廓的过渡条带。 */
interface Feature {
  readonly material: string;
  readonly ring: readonly Pt[];
  readonly box: Box;
  readonly stripBox: Box;
  readonly strip: readonly StripQuad[];
}

type Outline = { readonly material: string; readonly ring: readonly Pt[] };

function outlinesOf(ground: BakedGround, seed: number, amp: number): Outline[] {
  const jitter = (ring: readonly Pt[]): Pt[] => (amp > 0 ? jitterRing(ring, ATLAS.jitterStepM, amp, seed) : [...ring]);
  const areas = ground.areas.map((a) => ({ material: a.material, ring: jitter(a.pointsMm.map((p) => [p[0] / MM_PER_M, p[1] / MM_PER_M] as const)) }));
  const paths = ground.paths.map((p) => ({ material: p.material, ring: jitter(pathOutline(p, EDGE.arcStepDeg * DEG)) }));
  return [...areas, ...paths].filter((f) => f.ring.length >= 3);
}

function featuresOf(ground: BakedGround, seed: number, atlas: AtlasSpec): Feature[] {
  const outlines = outlinesOf(ground, seed, atlas.jitterAmpM ?? ATLAS.jitterAmpM);
  const half = stripHalfWidthM();
  const opts = { halfWidthM: half, tileMeters: ATLAS.tileMeters, maxMiter: EDGE.maxMiter, sampleOutM: EDGE.sampleOutM, subdivideM: EDGE.subdivideM, atlas };
  // 同材质要素交接处（广场接石巷）：落在别的同材质要素里、或贴着它边的段不铺条带。
  const buriedFor = (i: number, material: string) => (p: Pt): boolean =>
    outlines.some((g, k) => k !== i && g.material === material && nearOrInside(p, g.ring, EDGE.buriedTolM));
  return outlines.map((f, i) => ({
    ...f,
    box: boxOf(f.ring, 0),
    stripBox: boxOf(f.ring, half * EDGE.maxMiter),
    strip: stripQuads(f.ring, f.material, (p) => materialOutside(outlines, i, p, ground.defaultMaterial), { ...opts, buried: buriedFor(i, f.material) }),
  }));
}

/** 一个要素在块内的过渡条带：按母块分组，每组一个网格；没有过渡贴图的组不画（退回硬边）。 */
function stripNodes(f: Feature, r: GroundChunkRect, textures: MaterialTextures): MeshSimple[] {
  if (f.strip.length === 0 || !overlaps(f.stripBox, r)) return [];
  const out: MeshSimple[] = [];
  for (const [key, m] of stripMeshes(f.strip, r)) {
    const texture = textures[key];
    if (texture === undefined) continue;
    out.push(new MeshSimple({ texture, vertices: m.vertices, uvs: m.uvs, indices: m.indices }));
  }
  return out;
}

const DEFAULT_ATLAS = ATLAS as unknown as AtlasSpec;

/** atlas 是这张地图的图集（atlasFor）：过渡条带按它的过渡表选母块。 */
export function createAtlasGroundSource(textures: MaterialTextures, ground: BakedGround, seed: number, atlas: AtlasSpec = DEFAULT_ATLAS): GroundSource {
  const fallback = textures[ground.defaultMaterial] ?? textures["grass"];
  const tex = (m: string): Texture | undefined => textures[m] ?? fallback;
  // 贴图退回默认材质时，米数也按默认材质。
  const metresOf = (m: string): number => tileMetersOf(textures[m] !== undefined ? m : ground.defaultMaterial, atlas);
  // 铺贴顺序：default 铺满，再依次盖 areas、paths；最后铺全部过渡条带。
  const features = featuresOf(ground, seed, atlas);
  const m = projectionMatrix();
  const matrix = new Matrix(m.a, m.b, m.c, m.d, m.tx, m.ty);

  return {
    drawChunk(r) {
      const node = new Container({ label: `ground-atlas-${r.cx}-${r.cy}` });
      node.setFromMatrix(matrix);
      if (fallback !== undefined) node.addChild(layer(fallback, r, metresOf(ground.defaultMaterial)));
      // 每个要素：先铺自己的材质，紧跟着铺自己边界的过渡条带（盖住自己的硬边，又被更上层的要素盖住）。
      for (const f of features) {
        const t = tex(f.material);
        if (t !== undefined && overlaps(f.box, r)) {
          const mask = new Graphics();
          // 铺满层向外放大 fillGrowM：相邻的同材质区域（广场接石巷）交接处不露草缝，放大的部分被过渡条带盖住。
          mask.poly(insetRing(f.ring, -EDGE.fillGrowM, EDGE.maxMiter).flat()).fill();
          const over = layer(t, r, metresOf(f.material));
          over.mask = mask;
          node.addChild(mask, over);
        }
        for (const s of stripNodes(f, r, textures)) node.addChild(s);
      }
      return node;
    },
  };
}

/** 乘色（multiply）后把原图的透明度盖回去：只改颜色，不改形状。 */
function multiply(ctx: CanvasRenderingContext2D, w: number, h: number, tint: string | undefined): void {
  if (tint === undefined) return;
  const shape = document.createElement("canvas");
  shape.width = w;
  shape.height = h;
  shape.getContext("2d")?.drawImage(ctx.canvas, 0, 0);
  ctx.globalCompositeOperation = "multiply";
  ctx.fillStyle = tint;
  ctx.fillRect(0, 0, w, h);
  ctx.globalCompositeOperation = "destination-in";
  ctx.drawImage(shape, 0, 0);
  ctx.globalCompositeOperation = "source-over";
}

function sliceCanvas(image: CanvasImageSource, tile: Tile, cellPx: number, tint?: string): HTMLCanvasElement {
  const r = atlasTileRect(tile, cellPx);
  const canvas = document.createElement("canvas");
  canvas.width = r.w;
  canvas.height = r.h;
  const ctx = canvas.getContext("2d");
  if (!ctx) return canvas;
  ctx.drawImage(image, r.x, r.y, r.w, r.h, 0, 0, r.w, r.h);
  multiply(ctx, r.w, r.h, tint);
  return canvas;
}

/** 过渡母块的中间一段，两头渐隐到透明（与世界对齐的基础块融合）。 */
function edgeCanvas(image: CanvasImageSource, tile: Tile, cellPx: number, tint?: string): HTMLCanvasElement {
  const r = atlasTileRect(tile, cellPx);
  const c = edgeCrop(cellPx);
  const canvas = document.createElement("canvas");
  canvas.width = r.w;
  canvas.height = c.h;
  const ctx = canvas.getContext("2d");
  if (!ctx) return canvas;
  ctx.drawImage(image, r.x, r.y + c.y, r.w, c.h, 0, 0, r.w, c.h);
  multiply(ctx, r.w, c.h, tint);
  // 逐行擦掉一部分不透明度：第 k 行（离边 k 像素）留下 k / fadePx。只动透明度，不用颜色。
  ctx.globalCompositeOperation = "destination-out";
  for (let k = 0; k < c.fadePx; k += 1) {
    ctx.globalAlpha = 1 - k / c.fadePx;
    ctx.fillRect(0, k, r.w, 1);
    ctx.fillRect(0, c.h - 1 - k, r.w, 1);
  }
  return canvas;
}

/** 图集图片的实际像素宽度（HTMLImageElement 用 naturalWidth，画布与位图用 width）。 */
function imageWidth(image: CanvasImageSource): number {
  if (typeof HTMLImageElement !== "undefined" && image instanceof HTMLImageElement) return image.naturalWidth;
  return "width" in image && typeof image.width === "number" ? image.width : ATLAS.tilePx * ATLAS.columns;
}

/** 把图集图片按材质切成可平铺的贴图（每格一张画布，平铺不串到邻格），另切出过渡条带贴图（沿边界方向重复）。
 *  atlas 是这张地图的图集（atlasFor）；格子大小按默认图集的列数算。 */
export function sliceAtlas(image: CanvasImageSource, toTexture: (canvas: HTMLCanvasElement) => Texture, atlas: AtlasSpec = DEFAULT_ATLAS): MaterialTextures {
  const out: Record<string, Texture> = {};
  const cellPx = cellPxOf(imageWidth(image));
  for (const [material, tile] of Object.entries(atlas.materials)) out[material] = toTexture(sliceCanvas(image, tile, cellPx, tintOf(atlas, material)));
  for (const [pair, tile] of Object.entries(atlas.transitions)) {
    const [a = "", b = ""] = pair.split(">");
    // 过渡条带按外侧材质（a）的乘色：条带画在 a 一侧、渐隐进 b。
    const t = toTexture(edgeCanvas(image, tile, cellPx, tintOf(atlas, a)));
    t.source.addressMode = "repeat";
    out[transitionKey(a, b)] = t;
  }
  return out;
}
