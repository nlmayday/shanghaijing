import { describe, expect, it } from "vitest";
import type { Pt } from "./atlas-layout";
import { clipToRect, materialOutside, stripMeshes, stripQuads, type UvPt } from "./ground-strip";
import { transitionKey } from "./ground-transition";

const square: Pt[] = [[0, 0], [10, 0], [10, 10], [0, 10]];
const OPTS = { halfWidthM: 1, tileMeters: 4, maxMiter: 2 };

describe("沿材质边界的过渡条带", () => {
  it("每条边一个四边形；外侧顶点在多边形外、内侧在内，条带宽 2×半宽", () => {
    const quads = stripQuads(square, "dirt", () => "grass", OPTS);
    expect(quads).toHaveLength(4);
    const q = quads[0];
    if (!q) throw new Error("no quad");
    // 第 0 条边 (0,0)→(10,0)：外侧在 y<0
    const [o0, o1, i1, i0] = q.pts;
    expect(o0[3]).toBe(0);
    expect(i0[3]).toBe(1);
    expect(o0[1]).toBeCloseTo(-1, 9);
    expect(i0[1]).toBeCloseTo(1, 9);
    expect(o1[1]).toBeCloseTo(-1, 9);
    expect(i1[1]).toBeCloseTo(1, 9);
    expect(q.key).toBe(transitionKey("grass", "dirt"));
  });

  it("顺时针给出的多边形，外侧照样朝外", () => {
    const quads = stripQuads([...square].reverse(), "dirt", () => "grass", OPTS);
    for (const q of quads) {
      const [o0, , , i0] = q.pts;
      const outside = o0[0] < 0 || o0[0] > 10 || o0[1] < 0 || o0[1] > 10;
      const inside = i0[0] > 0 && i0[0] < 10 && i0[1] > 0 && i0[1] < 10;
      expect(outside && inside).toBe(true);
    }
  });

  it("u 沿边界累计长度 / 一格米数（相邻段贴图接得上）", () => {
    const quads = stripQuads(square, "dirt", () => "grass", OPTS);
    expect(quads.map((q) => [q.pts[0][2], q.pts[1][2]])).toEqual([[0, 2.5], [2.5, 5], [5, 7.5], [7.5, 10]]);
  });

  it("外侧是 B 材质时翻转：外侧 v=1", () => {
    const [q] = stripQuads(square, "grass", () => "dirt", OPTS);
    expect(q?.pts[0][3]).toBe(1);
    expect(q?.pts[3][3]).toBe(0);
  });

  it("外侧与内侧同材质、或没有过渡块的段不画", () => {
    const quads = stripQuads(square, "dirt", (mid) => (mid[1] < 0 ? "dirt" : "grass"), OPTS);
    expect(quads).toHaveLength(3);
  });

  it("尖角的斜接长度不超过 maxMiter 倍半宽", () => {
    const spike: Pt[] = [[0, 0], [10, 0], [0, 1]];
    for (const q of stripQuads(spike, "dirt", () => "grass", OPTS)) {
      const [o0, , , i0] = q.pts;
      expect(Math.hypot(o0[0] - i0[0], o0[1] - i0[1])).toBeLessThanOrEqual(2 * 2 + 1e-9);
    }
  });
});

describe("外侧材质：取除自己以外最上层包含该点的要素，没有就是默认材质", () => {
  const rings = [
    { material: "stone", ring: square },
    { material: "dirt", ring: [[5, -5], [20, -5], [20, 5], [5, 5]] as Pt[] },
  ];
  it("按铺贴顺序取最上层", () => {
    expect(materialOutside(rings, -1, [7, 2], "grass")).toBe("dirt");
    expect(materialOutside(rings, 1, [7, 2], "grass")).toBe("stone");
    expect(materialOutside(rings, 0, [-3, 2], "grass")).toBe("grass");
  });
});

describe("按块裁切（条带只画在块内，相邻块不重复叠加）", () => {
  const rect = { x0: 0, y0: 0, x1: 10, y1: 10 };
  it("完全在块内：原样", () => {
    const poly: UvPt[] = [[1, 1, 0, 0], [3, 1, 1, 0], [3, 3, 1, 1], [1, 3, 0, 1]];
    expect(clipToRect(poly, rect)).toEqual(poly);
  });
  it("跨出块边：裁到边上，uv 按比例插值", () => {
    const poly: UvPt[] = [[-2, 1, 0, 0], [2, 1, 1, 0], [2, 3, 1, 1], [-2, 3, 0, 1]];
    const out = clipToRect(poly, rect);
    for (const p of out) expect(p[0]).toBeGreaterThanOrEqual(0);
    const onEdge = out.filter((p) => p[0] === 0);
    expect(onEdge).toHaveLength(2);
    for (const p of onEdge) expect(p[2]).toBeCloseTo(0.5, 9);
  });
  it("完全在块外：空", () => {
    expect(clipToRect([[-5, -5, 0, 0], [-4, -5, 1, 0], [-4, -4, 1, 1]], rect)).toEqual([]);
  });

  it("stripMeshes 按过渡块分组，三角形扇形展开", () => {
    const quads = stripQuads(square, "dirt", (mid) => (mid[0] > 9 ? "stone" : "grass"), OPTS);
    const meshes = stripMeshes(quads, { x0: -5, y0: -5, x1: 15, y1: 15 });
    expect([...meshes.keys()].sort()).toEqual([transitionKey("dirt", "stone"), transitionKey("grass", "dirt")].sort());
    const g = meshes.get(transitionKey("grass", "dirt"));
    expect(g?.indices.length).toBe(3 * 2 * 3);
    expect(g?.vertices.length).toBe(4 * 2 * 3);
    expect(g?.uvs.length).toBe(g?.vertices.length);
  });
});
