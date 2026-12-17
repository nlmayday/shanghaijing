// 崖顶（w01 2026-12-17）：阻挡顶面原来整块平铺岩石，看着像石桌。改成外圈一道岩石沿、里面铺压暗的草地，
// 岩石沿和草地之间铺“草→岩石”过渡条带。画在顶面容器里（世界米坐标），整块用阻挡轮廓做遮罩。
import { Container, Graphics, MeshSimple, TilingSprite, type Texture } from "pixi.js";
import config from "../render-config.json";
import { ATLAS, type Pt } from "./atlas-layout";
import { insetRing, stripMeshes, stripQuads } from "./ground-strip";
import { stripHalfWidthM } from "./ground-transition";

const PLATEAU = config.blockers.plateau;

/** 崖顶用的贴图：草地平铺与“草→岩石”过渡条带。 */
export interface PlateauArt {
  readonly grass: Texture;
  readonly rim: Texture;
}

const boxOf = (ring: readonly Pt[]): { x0: number; y0: number; x1: number; y1: number } => {
  const xs = ring.map((p) => p[0]);
  const ys = ring.map((p) => p[1]);
  return { x0: Math.min(...xs), y0: Math.min(...ys), x1: Math.max(...xs), y1: Math.max(...ys) };
};

function tiled(texture: Texture, ring: readonly Pt[], tint: number): TilingSprite {
  const b = boxOf(ring);
  const t = new TilingSprite({ texture, width: b.x1 - b.x0, height: b.y1 - b.y0 });
  t.position.set(b.x0, b.y0);
  t.tilePosition.set(-b.x0, -b.y0);
  t.tileScale.set(ATLAS.tileMeters / texture.width);
  t.tint = tint;
  return t;
}

const maskOf = (ring: readonly Pt[]): Graphics => new Graphics().poly(ring.flat()).fill({ color: 0xffffff });

/** 崖顶的草地与过渡条带（岩石底由调用方先铺满整个顶面）；grassTint 来自 tokens 的 --world-plateau-grass。 */
export function plateauLayers(ring: readonly Pt[], art: PlateauArt, grassTint: number): Container {
  const node = new Container({ label: "plateau" });
  const inner = insetRing(ring, PLATEAU.rimM, ATLAS.edge.maxMiter);
  const grassMask = maskOf(inner);
  const grass = tiled(art.grass, inner, grassTint);
  grass.mask = grassMask;
  node.addChild(grassMask, grass);
  const quads = stripQuads(inner, "grass", () => "rock", { halfWidthM: stripHalfWidthM(), tileMeters: ATLAS.tileMeters, maxMiter: ATLAS.edge.maxMiter, subdivideM: ATLAS.edge.subdivideM });
  const strips = new Container({ label: "plateau-rim" });
  for (const m of stripMeshes(quads, boxOf(ring)).values()) {
    const mesh = new MeshSimple({ texture: art.rim, vertices: m.vertices, uvs: m.uvs, indices: m.indices });
    mesh.tint = grassTint;
    strips.addChild(mesh);
  }
  const rimMask = maskOf(ring);
  strips.mask = rimMask;
  node.addChild(rimMask, strips);
  return node;
}
