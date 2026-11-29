import { describe, expect, it } from "vitest";
import { hatchSegments } from "./hatch";

const square = [
  { sx: 0, sy: 0 },
  { sx: 10, sy: 0 },
  { sx: 10, sy: 10 },
  { sx: 0, sy: 10 },
];

describe("斜纹裁剪", () => {
  it("线段都落在多边形内、在 sx+sy=常数 的线上，常数是间距的整数倍", () => {
    const segs = hatchSegments(square, 5);
    expect(segs.length).toBeGreaterThan(0);
    for (const s of segs) {
      const c = s.a.sx + s.a.sy;
      expect(s.b.sx + s.b.sy).toBeCloseTo(c, 9);
      expect(c % 5).toBeCloseTo(0, 9);
      for (const p of [s.a, s.b]) {
        expect(p.sx).toBeGreaterThanOrEqual(-1e-9);
        expect(p.sx).toBeLessThanOrEqual(10 + 1e-9);
        expect(p.sy).toBeGreaterThanOrEqual(-1e-9);
        expect(p.sy).toBeLessThanOrEqual(10 + 1e-9);
      }
    }
  });

  it("正方形间距 5：c=5、10、15 三条，长度分别为 5√2、10√2、5√2", () => {
    const lens = hatchSegments(square, 5)
      .map((s) => Math.hypot(s.a.sx - s.b.sx, s.a.sy - s.b.sy))
      .sort((x, y) => x - y);
    expect(lens).toHaveLength(3);
    expect(lens[0]).toBeCloseTo(5 * Math.SQRT2, 6);
    expect(lens[2]).toBeCloseTo(10 * Math.SQRT2, 6);
  });

  it("凹多边形按奇偶配对：不会连出多边形外的线段", () => {
    // U 形：中间缺口 sx 在 4..6、sy 在 0..6。
    const u = [
      { sx: 0, sy: 0 },
      { sx: 4, sy: 0 },
      { sx: 4, sy: 6 },
      { sx: 6, sy: 6 },
      { sx: 6, sy: 0 },
      { sx: 10, sy: 0 },
      { sx: 10, sy: 10 },
      { sx: 0, sy: 10 },
    ];
    for (const s of hatchSegments(u, 1)) {
      const mx = (s.a.sx + s.b.sx) / 2;
      const my = (s.a.sy + s.b.sy) / 2;
      expect(mx > 4 && mx < 6 && my < 6).toBe(false);
    }
  });

  it("退化输入没有线段", () => {
    expect(hatchSegments([], 5)).toEqual([]);
    expect(hatchSegments(square, 0)).toEqual([]);
  });
});
