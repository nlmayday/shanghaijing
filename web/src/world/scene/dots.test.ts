// 减速区的点阵纹理（总指挥 2026-12-29：减速区用另一种纹理，不能只靠颜色）：点固定在屏幕网格上，只取多边形内的点。
import { describe, expect, it } from "vitest";
import { dotPoints } from "./dots";

// 边不落在网格线上（1 到 41），避免边上的点算里算外的歧义。
const square = [
  { sx: 1, sy: 1 },
  { sx: 41, sy: 1 },
  { sx: 41, sy: 41 },
  { sx: 1, sy: 41 },
];

describe("点阵纹理", () => {
  it("点全部在多边形内，间距按网格", () => {
    const pts = dotPoints(square, 10);
    expect(pts.length).toBeGreaterThan(8);
    for (const p of pts) {
      expect(p.sx).toBeGreaterThan(1);
      expect(p.sx).toBeLessThan(41);
      expect(p.sy).toBeGreaterThan(1);
      expect(p.sy).toBeLessThan(41);
    }
  });

  it("隔行错开半格，和斜纹、方格都不一样", () => {
    const pts = dotPoints(square, 10);
    const rowA = pts.filter((p) => p.sy === 10).map((p) => p.sx);
    const rowB = pts.filter((p) => p.sy === 20).map((p) => p.sx);
    expect(rowA).toEqual([10, 20, 30, 40]);
    expect(rowB).toEqual([5, 15, 25, 35]);
  });

  it("网格固定在屏幕上：多边形平移不足一格时点的坐标仍落在同一网格", () => {
    const moved = square.map((p) => ({ sx: p.sx + 3, sy: p.sy + 3 }));
    for (const p of dotPoints(moved, 10)) expect(p.sy % 10).toBe(0);
  });

  it("间距不合法或多边形不足三点时没有点", () => {
    expect(dotPoints(square, 0)).toEqual([]);
    expect(dotPoints(square.slice(0, 2), 10)).toEqual([]);
  });
});
