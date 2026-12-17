import { MeshSimple, Texture, TilingSprite } from "pixi.js";
import { describe, expect, it } from "vitest";
import type { BakedGround } from "../predict/bake-types";
import { worldToScreen } from "../projection";
import { createAtlasGroundSource } from "./atlas-ground";
import { atlasFor } from "./atlas-layout";
import { transitionKey } from "./ground-transition";

const ground: BakedGround = {
  defaultMaterial: "grass",
  areas: [{ material: "stone", pointsMm: [[10000, 10000], [20000, 10000], [20000, 20000], [10000, 20000]] }],
  paths: [{ material: "dirt", pointsMm: [[0, 30000], [60000, 30000]], widthMm: 3000 }],
};
const textures = { grass: Texture.WHITE, dirt: Texture.WHITE, stone: Texture.WHITE, shallow_water: Texture.WHITE };

describe("地表图集地面来源（P1-C20）", () => {
  const source = createAtlasGroundSource(textures, ground, 1);

  it("块容器带投影矩阵：块内米坐标画到与 worldToScreen 一致的位置", () => {
    const node = source.drawChunk({ cx: 0, cy: 0, x0: 0, y0: 0, x1: 22, y1: 22 });
    node.updateLocalTransform();
    const p = node.localTransform.apply({ x: 5, y: 7 });
    const s = worldToScreen({ x: 5, y: 7 });
    expect(p.x).toBeCloseTo(s.sx, 6);
    expect(p.y).toBeCloseTo(s.sy, 6);
  });

  it("默认材质铺满整块；与块相交的区域、路线各盖一层（按铺贴顺序），不相交的不画", () => {
    const a = source.drawChunk({ cx: 0, cy: 0, x0: 0, y0: 0, x1: 22, y1: 22 });
    const tilesA = a.children.filter((c) => c instanceof TilingSprite);
    expect(tilesA).toHaveLength(2);
    const b = source.drawChunk({ cx: 0, cy: 1, x0: 0, y0: 22, x1: 22, y1: 44 });
    expect(b.children.filter((c) => c instanceof TilingSprite)).toHaveLength(2);
    const c = source.drawChunk({ cx: 5, cy: 5, x0: 110, y0: 110, x1: 132, y1: 132 });
    expect(c.children.filter((x) => x instanceof TilingSprite)).toHaveLength(1);
  });

  it("材质交界铺过渡条带网格（P1-C19）：营地边、路边各有，块内没有交界的不画", () => {
    const withEdges = createAtlasGroundSource({ ...textures, [transitionKey("grass", "stone")]: Texture.WHITE, [transitionKey("grass", "dirt")]: Texture.WHITE }, ground, 1);
    const camp = withEdges.drawChunk({ cx: 0, cy: 0, x0: 0, y0: 0, x1: 22, y1: 22 });
    const meshes = camp.children.filter((c) => c instanceof MeshSimple);
    expect(meshes.length).toBeGreaterThanOrEqual(1);
    // 每个要素的条带紧跟在它自己的铺满层之后（盖住自己的硬边，又被更上层的要素盖住）
    const both = withEdges.drawChunk({ cx: 0, cy: 0, x0: 0, y0: 0, x1: 44, y1: 44 });
    const tiles = both.children.map((c, i) => (c instanceof TilingSprite ? i : -1)).filter((i) => i >= 0);
    expect(tiles).toHaveLength(3);
    const firstMesh = both.children.findIndex((c) => c instanceof MeshSimple);
    expect(firstMesh).toBeGreaterThan(tiles[1] ?? Infinity);
    expect(firstMesh).toBeLessThan(tiles[2] ?? Infinity);
    const road = withEdges.drawChunk({ cx: 1, cy: 1, x0: 22, y0: 22, x1: 44, y1: 44 });
    expect(road.children.filter((c) => c instanceof MeshSimple).length).toBeGreaterThanOrEqual(1);
    const far = withEdges.drawChunk({ cx: 5, cy: 5, x0: 110, y0: 110, x1: 132, y1: 132 });
    expect(far.children.filter((c) => c instanceof MeshSimple)).toHaveLength(0);
  });

  it("按地图图集选过渡（town01）：路肩上的石街用 stone>dirt 条带，默认图集的 dirt>stone 条带不用", () => {
    const town: BakedGround = { defaultMaterial: "dirt", areas: [{ material: "stone", pointsMm: [[10000, 10000], [20000, 10000], [20000, 20000], [10000, 20000]] }], paths: [] };
    const tex = { dirt: Texture.WHITE, stone: Texture.WHITE };
    const chunk = { cx: 0, cy: 0, x0: 0, y0: 0, x1: 22, y1: 22 };
    const meshes = (t: Record<string, Texture>) => createAtlasGroundSource(t, town, 1, atlasFor("town01")).drawChunk(chunk).children.filter((c) => c instanceof MeshSimple);
    expect(meshes({ ...tex, [transitionKey("stone", "dirt")]: Texture.WHITE }).length).toBeGreaterThanOrEqual(1);
    expect(meshes({ ...tex, [transitionKey("dirt", "stone")]: Texture.WHITE })).toHaveLength(0);
  });

  it("没有过渡贴图时退回硬边，不画条带", () => {
    const camp = source.drawChunk({ cx: 0, cy: 0, x0: 0, y0: 0, x1: 22, y1: 22 });
    expect(camp.children.filter((c) => c instanceof MeshSimple)).toHaveLength(0);
  });

  it("贴图连续：铺满层的贴图偏移按块的世界原点，相邻块接得上", () => {
    const n = source.drawChunk({ cx: 2, cy: 3, x0: 44, y0: 66, x1: 66, y1: 88 });
    const base = n.children.find((c) => c instanceof TilingSprite) as TilingSprite;
    expect(base.position.x).toBe(44);
    expect(base.position.y).toBe(66);
    expect(base.tilePosition.x).toBe(-44);
    expect(base.tilePosition.y).toBe(-66);
  });
});
