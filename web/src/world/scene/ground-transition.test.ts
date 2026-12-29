import { describe, expect, it } from "vitest";
import { ATLAS, atlasFor, atlasTileRect, tileMetersOf, tileOf } from "./atlas-layout";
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

describe("按地图选图集（town01 2026-12-17：山海城用自己的铺地图集）", () => {
  const town = atlasFor("town01");
  it("town01 用山海城图集；别的地图与未知地图用默认图集", () => {
    expect(town.id).toBe("ENV_TOWN01_CITY_ATLAS_V001");
    expect(atlasFor("w01")).toBe(ATLAS);
    expect(atlasFor("nope")).toBe(ATLAS);
  });

  it("山海城：数据里的 stone 取主街格、dirt 取路肩格；也认 street、plaza、courtyard、verge", () => {
    expect(tileOf("stone", town)).toEqual([0, 0]);
    expect(tileOf("dirt", town)).toEqual([3, 0]);
    expect(["street", "plaza", "courtyard", "verge"].map((m) => tileOf(m, town))).toEqual([[0, 0], [1, 0], [2, 0], [3, 0]]);
  });

  it("山海城：街接路肩用街→路肩母块（外侧路肩时翻转），坊院接路肩、街接广场、广场接坊院各有母块", () => {
    expect(transitionFor("dirt", "stone", town)).toEqual({ key: transitionKey("stone", "dirt"), tile: [1, 1], flip: true });
    expect(transitionFor("verge", "courtyard", town)?.tile).toEqual([2, 1]);
    expect(transitionFor("street", "plaza", town)?.tile).toEqual([0, 1]);
    expect(transitionFor("courtyard", "plaza", town)).toEqual({ key: transitionKey("plaza", "courtyard"), tile: [3, 1], flip: true });
    expect(transitionFor("grass", "stone", town)).toBeNull();
    // E 线 2026-12-29 补格：street>courtyard 在 [列4,行0]，plaza>verge 在 [列4,行1]（不再借格）
    expect(transitionFor("street", "courtyard", town)?.tile).toEqual([4, 0]);
    expect(transitionFor("verge", "plaza", town)).toEqual({ key: transitionKey("plaza", "verge"), tile: [4, 1], flip: true });
  });
});

describe("按材质的贴图米数（town01 2026-12-17：主街、广场砖缝太密，放大约 2 倍）", () => {
  it("山海城主街、广场、坊院的一格贴图覆盖更多米；路肩与默认图集按 tileMeters", () => {
    const town = atlasFor("town01");
    expect(tileMetersOf("street", town)).toBe(ATLAS.tileMeters * 2);
    expect(tileMetersOf("stone", town)).toBe(ATLAS.tileMeters * 2);
    expect(tileMetersOf("plaza", town)).toBe(ATLAS.tileMeters * 2);
    expect(tileMetersOf("courtyard", town)).toBeGreaterThan(ATLAS.tileMeters);
    expect(tileMetersOf("verge", town)).toBe(ATLAS.tileMeters);
    expect(tileMetersOf("stone", atlasFor("w01"))).toBe(ATLAS.tileMeters);
  });
});

// 黑水泽 w02 沼泽图集（总指挥 2026-12-17 定方案，后端改地表枚举）：ENV_W02_MARSH_ATLAS_V001 5×5 格（2026-12-29 由 5×4 扩，补 8 块过渡），“A>B”是 A 在上半。
describe("w02 沼泽图集", () => {
  const marsh = atlasFor("w02");
  it("按地图选沼泽图集；六种材质各有一格", () => {
    expect(marsh.id).toBe("ENV_W02_MARSH_ATLAS_V001");
    expect(tileOf("dry", marsh)).toEqual([0, 0]);
    expect(tileOf("mud", marsh)).toEqual([1, 0]);
    expect(tileOf("bank", marsh)).toEqual([2, 0]);
    expect(tileOf("shallow_water", marsh)).toEqual([3, 0]);
    expect(tileOf("bog", marsh)).toEqual([4, 0]);
    expect(tileOf("deep", marsh)).toEqual([0, 1]);
  });

  it("w02 正式铺沼泽材质后（后端 8802fe90）不再借格：图集只认六种沼泽材质加栈道木板，过渡键也只用它们", () => {
    const seven = ["bank", "bog", "deep", "dry", "mud", "plank", "shallow_water"];
    expect(Object.keys(marsh.materials).sort()).toEqual(seven);
    for (const key of Object.keys(marsh.transitions)) {
      for (const m of key.split(">")) expect(seven, `过渡 ${key}`).toContain(m);
    }
  });

  it("图集里有的过渡按原格", () => {
    expect(transitionFor("dry", "mud", marsh)?.tile).toEqual([3, 1]);
    expect(transitionFor("dry", "bank", marsh)?.tile).toEqual([4, 1]);
    expect(transitionFor("mud", "bank", marsh)?.tile).toEqual([0, 2]);
    expect(transitionFor("mud", "shallow_water", marsh)?.tile).toEqual([1, 2]);
    expect(transitionFor("bank", "shallow_water", marsh)?.tile).toEqual([2, 2]);
    expect(transitionFor("shallow_water", "bog", marsh)?.tile).toEqual([3, 2]);
    expect(transitionFor("shallow_water", "deep", marsh)?.tile).toEqual([4, 2]);
  });

  it("六种材质两两都有过渡，不出硬边", () => {
    const all = ["dry", "mud", "bank", "shallow_water", "bog", "deep"];
    for (const a of all) for (const b of all) if (a !== b) expect(transitionFor(a, b, marsh), `${a}|${b}`).not.toBeNull();
  });

  // 总指挥 2026-12-29：E 线补齐 8 块过渡（零基列、行），不再借格。
  it("补齐的 8 块过渡各用自己的格", () => {
    expect(transitionFor("dry", "shallow_water", marsh)?.tile).toEqual([2, 3]);
    expect(transitionFor("dry", "bog", marsh)?.tile).toEqual([3, 3]);
    expect(transitionFor("mud", "bog", marsh)?.tile).toEqual([4, 3]);
    expect(transitionFor("bank", "bog", marsh)?.tile).toEqual([0, 4]);
    expect(transitionFor("dry", "deep", marsh)?.tile).toEqual([1, 4]);
    expect(transitionFor("mud", "deep", marsh)?.tile).toEqual([2, 4]);
    expect(transitionFor("bank", "deep", marsh)?.tile).toEqual([3, 4]);
    expect(transitionFor("bog", "deep", marsh)?.tile).toEqual([4, 4]);
  });

  // 总指挥 2026-12-29：图集扩成 5×6，第 6 行是泽畔寨栈道木板与它到四种地表的过渡；一格 4 米。
  it("栈道木板：材质格、四块过渡格、一格 4 米", () => {
    expect(tileOf("plank", marsh)).toEqual([0, 5]);
    expect(transitionFor("plank", "shallow_water", marsh)?.tile).toEqual([1, 5]);
    expect(transitionFor("plank", "bank", marsh)?.tile).toEqual([2, 5]);
    expect(transitionFor("plank", "dry", marsh)?.tile).toEqual([3, 5]);
    expect(transitionFor("plank", "mud", marsh)?.tile).toEqual([4, 5]);
    expect(tileMetersOf("plank", marsh)).toBe(4);
  });
});
