import { describe, expect, it } from "vitest";
import { ATLAS, atlasTileRect } from "./atlas-layout";
import { edgeCrop, stripHalfWidthM, transitionFor, transitionKey } from "./ground-transition";

describe("过渡块选择（P1-E06：A 材质在上半、B 在下半的母块，客户端翻转得到另一侧）", () => {
  it("外侧是 A、内侧是 B：用母块原样（不翻转）", () => {
    expect(transitionFor("grass", "dirt")).toEqual({ key: transitionKey("grass", "dirt"), tile: [4, 0], flip: false });
    expect(transitionFor("dirt", "stone")).toEqual({ key: transitionKey("dirt", "stone"), tile: [2, 1], flip: false });
  });

  it("外侧是 B、内侧是 A：同一块上下翻转", () => {
    expect(transitionFor("stone", "dirt")).toEqual({ key: transitionKey("dirt", "stone"), tile: [2, 1], flip: true });
    expect(transitionFor("shallow_water", "grass")).toEqual({ key: transitionKey("grass", "shallow_water"), tile: [1, 1], flip: true });
  });

  it("六种过渡对应图集第 4 列第 0 行与第 1 行五格", () => {
    const pairs = [["grass", "dirt"], ["grass", "stone"], ["grass", "shallow_water"], ["dirt", "stone"], ["dirt", "shallow_water"], ["stone", "shallow_water"]] as const;
    const rects = pairs.map(([a, b]) => atlasTileRect(transitionFor(a, b)?.tile ?? [0, 0]));
    expect(rects.map((r) => [r.x, r.y])).toEqual([[2048, 0], [0, 512], [512, 512], [1024, 512], [1536, 512], [2048, 512]]);
  });

  it("同种材质不需要过渡；不认识的材质按草地", () => {
    expect(transitionFor("stone", "stone")).toBeNull();
    expect(transitionFor("lava", "grass")).toBeNull();
    expect(transitionFor("lava", "dirt")?.tile).toEqual([4, 0]);
  });
});

describe("过渡条带的裁切与宽度", () => {
  it("只取母块中间一段（交界线居中），两头按 fade 渐隐", () => {
    const c = edgeCrop();
    expect(c.y).toBe(Math.round(ATLAS.edge.cropTop * ATLAS.tilePx));
    expect(c.h).toBe(Math.round((ATLAS.edge.cropBottom - ATLAS.edge.cropTop) * ATLAS.tilePx));
    expect(c.fadePx).toBe(Math.round(ATLAS.edge.fade * c.h));
  });

  it("条带半宽（米）= 裁切段占母块的比例 × 一格米数 / 2，贴图比例与基础块一致", () => {
    expect(stripHalfWidthM()).toBeCloseTo(((ATLAS.edge.cropBottom - ATLAS.edge.cropTop) * ATLAS.tileMeters) / 2, 9);
  });
});

describe("过渡母块裁切随每格像素缩放", () => {
  it("图集被缩小时裁切段按比例缩小，渐隐像素随之缩小", () => {
    const small = edgeCrop(204.8);
    expect(small.y).toBe(Math.round(ATLAS.edge.cropTop * 204.8));
    expect(small.h).toBe(Math.round((ATLAS.edge.cropBottom - ATLAS.edge.cropTop) * 204.8));
    expect(small.fadePx).toBe(Math.round(ATLAS.edge.fade * small.h));
  });
});

describe("草地与岩石的过渡母块（5×3 图集第 2 行）", () => {
  it("grass>rock 在 [1,2]；外侧是岩石时上下翻转", () => {
    expect(transitionFor("grass", "rock")).toEqual({ key: "grass>rock", tile: [1, 2], flip: false });
    expect(transitionFor("rock", "grass")).toEqual({ key: "grass>rock", tile: [1, 2], flip: true });
  });
});
