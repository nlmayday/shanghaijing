import { describe, expect, it } from "vitest";
import { worldToScreen } from "../projection";
import { ATLAS, atlasTileRect, jitterRing, pathShapes, projectionMatrix, tileOf } from "./atlas-layout";

describe("地表图集切片（ENV_QINGQIU_OUTER_ATLAS_V001，5×2 格，每格 512）", () => {
  it("四种基础材质对应第 0 行前四格", () => {
    expect(atlasTileRect(tileOf("grass"))).toEqual({ x: 0, y: 0, w: 512, h: 512 });
    expect(atlasTileRect(tileOf("dirt"))).toEqual({ x: 512, y: 0, w: 512, h: 512 });
    expect(atlasTileRect(tileOf("stone"))).toEqual({ x: 1024, y: 0, w: 512, h: 512 });
    expect(atlasTileRect(tileOf("shallow_water"))).toEqual({ x: 1536, y: 0, w: 512, h: 512 });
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

describe("路线带：每段一个四边形，每个折点一个圆（并集就是带宽内的区域）", () => {
  it("3 个点的路线：2 段加 3 个圆，四边形宽度等于带宽", () => {
    const shapes = pathShapes({ material: "dirt", pointsMm: [[0, 0], [10000, 0], [10000, 10000]], widthMm: 3000 });
    expect(shapes.filter((s) => s.kind === "quad")).toHaveLength(2);
    expect(shapes.filter((s) => s.kind === "circle")).toHaveLength(3);
    const quad = shapes.find((s) => s.kind === "quad");
    if (quad?.kind !== "quad") throw new Error("no quad");
    const [p0, , , p3] = quad.points;
    expect(Math.hypot(p0[0] - p3[0], p0[1] - p3[1])).toBeCloseTo(3, 9);
  });
});
