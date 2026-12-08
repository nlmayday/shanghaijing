import { describe, expect, it } from "vitest";
import { blockerSides } from "./blocker-shape";

// 阻挡画成矮石台：只画朝镜头的侧面（镜头从西南看向东北，朝镜头即外法线指向 x+y 减小的方向）。
const SQUARE_CCW = [[0, 0], [2, 0], [2, 2], [0, 2]] as const;
const SQUARE_CW = [[0, 0], [0, 2], [2, 2], [2, 0]] as const;

describe("阻挡侧面（朝镜头的面）", () => {
  it("正方形只有南面（y 减小）与西面（x 减小）朝镜头；顶点顺序不影响结果", () => {
    for (const poly of [SQUARE_CCW, SQUARE_CW]) {
      const sides = blockerSides(poly, 1);
      expect(sides).toHaveLength(2);
      const keys = sides.map((s) => s.points.map((p) => `${p.x},${p.y},${p.z}`).join(" ")).sort();
      expect(keys.some((k) => k.includes("0,0,0") && k.includes("2,0,0"))).toBe(true);
      expect(keys.some((k) => k.includes("0,2,0") && k.includes("0,0,0"))).toBe(true);
    }
  });

  it("每个侧面是底边两点加抬高 heightM 的两点", () => {
    const [s] = blockerSides(SQUARE_CCW, 0.8);
    expect(s?.points.map((p) => p.z)).toEqual([0, 0, 0.8, 0.8]);
  });

  it("西面（外法线偏向 x 减小）是受光面，南面是背光面", () => {
    const sides = blockerSides(SQUARE_CCW, 1);
    const west = sides.find((s) => s.points.every((p) => p.x === 0));
    const south = sides.find((s) => s.points.every((p) => p.y === 0));
    expect(west?.lit).toBe(true);
    expect(south?.lit).toBe(false);
  });

  it("少于 3 个点或高度不为正时没有侧面", () => {
    expect(blockerSides([[0, 0], [1, 1]], 1)).toEqual([]);
    expect(blockerSides(SQUARE_CCW, 0)).toEqual([]);
  });
});
