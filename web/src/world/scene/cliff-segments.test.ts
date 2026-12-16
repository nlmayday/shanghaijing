import { describe, expect, it } from "vitest";
import { cliffSegments } from "./cliff-segments";

// 阻挡朝镜头的侧面贴崖面（E 线 2026-12-15 交付三段 768×256，可任意接续轮换）：每条侧边按一段崖面的世界宽度切段，
// 每段选一张崖面，选法确定（同一张图每次进来都一样），相邻两段不重复。
describe("崖面切段", () => {
  // 逆时针的 8×4 矩形：朝镜头的是南边（y=0）和西边（x=0）。
  const rect: readonly (readonly [number, number])[] = [[0, 0], [8, 0], [8, 4], [0, 4]];

  it("只给朝镜头的边切段，段长等于一段崖面宽，末段按剩余长度", () => {
    const segs = cliffSegments(rect, { widthM: 3, variants: 3, seed: 1 });
    const south = segs.filter((s) => s.a.y === 0 && s.b.y === 0);
    const west = segs.filter((s) => s.a.x === 0 && s.b.x === 0);
    expect(segs.length).toBe(south.length + west.length);
    expect(south.map((s) => s.lengthM)).toEqual([3, 3, 2]);
    expect(west.map((s) => s.lengthM)).toEqual([3, 1]);
  });

  it("段首尾相接，沿边方向连续", () => {
    const south = cliffSegments(rect, { widthM: 3, variants: 3, seed: 1 }).filter((s) => s.a.y === 0 && s.b.y === 0);
    expect(south[0]?.a).toEqual({ x: 0, y: 0 });
    expect(south[0]?.b).toEqual(south[1]?.a);
    expect(south[2]?.b).toEqual({ x: 8, y: 0 });
  });

  it("受光面与背光面沿用石台的判定（外法线偏 x 减小为受光）", () => {
    const segs = cliffSegments(rect, { widthM: 3, variants: 3, seed: 1 });
    expect(segs.filter((s) => s.a.x === 0 && s.b.x === 0).every((s) => s.lit)).toBe(true);
    expect(segs.filter((s) => s.a.y === 0 && s.b.y === 0).every((s) => !s.lit)).toBe(true);
  });

  it("选哪张崖面是确定的；相邻两段不重复；变体号在范围内", () => {
    const a = cliffSegments(rect, { widthM: 1, variants: 3, seed: 7 });
    const b = cliffSegments(rect, { widthM: 1, variants: 3, seed: 7 });
    expect(a.map((s) => s.variant)).toEqual(b.map((s) => s.variant));
    for (let i = 1; i < a.length; i++) expect(a[i]?.variant).not.toBe(a[i - 1]?.variant);
    expect(a.every((s) => s.variant >= 0 && s.variant < 3)).toBe(true);
  });

  it("顺时针给的多边形结果一样（只看朝向，不看绕向）", () => {
    const cw = [...rect].reverse();
    const lens = (r: readonly (readonly [number, number])[]): number => cliffSegments(r, { widthM: 3, variants: 3, seed: 1 }).reduce((n, s) => n + s.lengthM, 0);
    expect(lens(cw)).toBe(lens(rect));
  });

  it("退化输入不出段", () => {
    expect(cliffSegments([[0, 0], [1, 0]], { widthM: 3, variants: 3, seed: 1 })).toEqual([]);
    expect(cliffSegments(rect, { widthM: 0, variants: 3, seed: 1 })).toEqual([]);
    expect(cliffSegments(rect, { widthM: 3, variants: 0, seed: 1 })).toEqual([]);
  });
});
