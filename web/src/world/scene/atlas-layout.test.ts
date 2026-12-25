import { describe, expect, it } from "vitest";
import { worldToScreen } from "../projection";
import { ATLAS, atlasFor, atlasTileRect, jitterRing, projectionMatrix, tileOf, cellPxOf, tintOf } from "./atlas-layout";

describe("地表图集切片（ENV_QINGQIU_OUTER_ATLAS_V001，5×3 格，每格 512）", () => {
  it("岩石在第 2 行第 0 格（E 线 2026-12-15 交付）", () => {
    expect(atlasTileRect(tileOf("rock"))).toEqual({ x: 0, y: 1024, w: 512, h: 512 });
  });

  it("四种基础材质对应第 0 行前四格", () => {
    expect(atlasTileRect(tileOf("grass"))).toEqual({ x: 0, y: 0, w: 512, h: 512 });
    expect(atlasTileRect(tileOf("dirt"))).toEqual({ x: 512, y: 0, w: 512, h: 512 });
    expect(atlasTileRect(tileOf("stone"))).toEqual({ x: 1024, y: 0, w: 512, h: 512 });
    expect(atlasTileRect(tileOf("shallow_water"))).toEqual({ x: 1536, y: 0, w: 512, h: 512 });
  });

  it("第 3 行新增草岩：岩石 [0,2]、草到岩过渡 [1,2]（2560×1536，P2 青丘崖面）", () => {
    expect(atlasTileRect(tileOf("rock"))).toEqual({ x: 0, y: 1024, w: 512, h: 512 });
    const t = ATLAS.transitions as unknown as Record<string, readonly [number, number]>;
    expect(t["grass>rock"]).toEqual([1, 2]);
  });

  it("不认识的材质按草地", () => {
    expect(tileOf("lava")).toEqual(tileOf("grass"));
  });

  it("一格贴图覆盖的世界米数来自配置", () => {
    expect(ATLAS.tileMeters).toBeGreaterThan(0);
  });
});

describe("俯视贴图到等距画面的仿射矩阵", () => {
  it("把米坐标映射到与 worldToScreen 相同的屏幕位置", () => {
    const m = projectionMatrix();
    for (const [x, y] of [[0, 0], [3, 0], [0, 5], [12.5, -4]] as const) {
      const s = worldToScreen({ x, y });
      expect(m.a * x + m.c * y + m.tx).toBeCloseTo(s.sx, 9);
      expect(m.b * x + m.d * y + m.ty).toBeCloseTo(s.sy, 9);
    }
  });
});

describe("材质边缘抖动（营地、路边不像地砖的直边）", () => {
  const square: readonly (readonly [number, number])[] = [[0, 0], [10, 0], [10, 10], [0, 10]];

  it("按步长细分边，偏移不超过振幅，结果确定", () => {
    const a = jitterRing(square, 0.5, 0.3, 7);
    const b = jitterRing(square, 0.5, 0.3, 7);
    expect(a).toEqual(b);
    expect(a.length).toBeGreaterThanOrEqual(80);
    for (const [x, y] of a) {
      const dEdge = Math.min(Math.abs(x), Math.abs(x - 10), Math.abs(y), Math.abs(y - 10));
      expect(dEdge).toBeLessThanOrEqual(0.3 + 1e-9);
    }
  });

  it("振幅为 0 时只细分不偏移", () => {
    for (const [x, y] of jitterRing(square, 1, 0, 1)) {
      const onEdge = x === 0 || x === 10 || y === 0 || y === 10;
      expect(onEdge).toBe(true);
    }
  });
});

// 总指挥 2026-12-02 部署后发现：素材管线把 2560×1024 的图集缩成了 1024×410，客户端按写死的 512 取格，大半取到图外。
// 每格像素改按图集实际宽度除以列数算，图集被缩放也能取对格（只是变糊）。
describe("每格像素按图集实际尺寸算", () => {
  it("原尺寸 2560 宽：每格 512；被缩到 1024 宽：每格 204.8", () => {
    expect(cellPxOf(2560)).toBe(512);
    expect(cellPxOf(1024)).toBeCloseTo(204.8, 6);
  });

  it("按传入的每格像素切格，坐标取整，不越出图集", () => {
    const cell = cellPxOf(1024);
    expect(atlasTileRect([4, 1], cell)).toEqual({ x: 819, y: 205, w: 205, h: 205 });
    const r = atlasTileRect([4, 1], cell);
    expect(r.x + r.w).toBeLessThanOrEqual(1024);
    expect(atlasTileRect([1, 0])).toEqual({ x: 512, y: 0, w: 512, h: 512 });
  });
});

// W03 赤炎山（后端 c4a1c1bc，2026-12-25）：正式图集 ENV_W03_VOLCANO_ATLAS_V001 未画前借黑水泽图集格、整体乘色顶上。
describe("赤炎山地表占位图集", () => {
  const w03 = atlasFor("w03");

  it("七种火山材质与九种过渡都有格子（地图里的材质名不回退成默认格）", () => {
    expect(Object.keys(w03.materials).sort()).toEqual(["ash", "basalt", "cinder", "crust", "magma", "rift", "slab"]);
    expect(Object.keys(w03.transitions).sort()).toEqual(
      ["ash>basalt", "ash>cinder", "ash>crust", "basalt>crust", "cinder>basalt", "cinder>crust", "cinder>slab", "crust>magma", "crust>rift"].sort(),
    );
  });

  it("乘色：材质有单独色用单独色，否则用整张图集的色；没配乘色的图集不染", () => {
    expect(w03.tint).toMatch(/^#[0-9a-f]{6}$/u);
    expect(tintOf(w03, "magma")).toBe(w03.tints?.["magma"]);
    expect(tintOf(w03, "magma")).not.toBe(w03.tint);
    expect(tintOf(w03, "rift")).toBe(w03.tint);
    expect(tintOf(atlasFor("w02"), "mud")).toBeUndefined();
  });
});
