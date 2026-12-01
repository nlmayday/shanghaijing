import { describe, expect, it } from "vitest";
import type { Pt } from "./atlas-layout";
import { pathOutline, pointInRing, signedArea } from "./ground-outline";

const distToSeg = (p: Pt, a: Pt, b: Pt): number => {
  const dx = b[0] - a[0];
  const dy = b[1] - a[1];
  const t = Math.max(0, Math.min(1, ((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / (dx * dx + dy * dy)));
  return Math.hypot(p[0] - a[0] - t * dx, p[1] - a[1] - t * dy);
};
const distToLine = (p: Pt, line: readonly Pt[]): number =>
  Math.min(...line.slice(1).map((b, i) => distToSeg(p, line[i] as Pt, b)));

const ARC = Math.PI / 12;

describe("路线外轮廓（整条带一个闭合多边形，不再由分段四边形与圆拼成）", () => {
  it("直路：轮廓每一点离中线都正好半宽，两头是半圆端帽", () => {
    const ring = pathOutline({ material: "dirt", pointsMm: [[0, 0], [10000, 0]], widthMm: 3000 }, ARC);
    for (const p of ring) expect(distToLine(p, [[0, 0], [10, 0]])).toBeCloseTo(1.5, 9);
    expect(Math.min(...ring.map((p) => p[0]))).toBeCloseTo(-1.5, 9);
    expect(Math.max(...ring.map((p) => p[0]))).toBeCloseTo(11.5, 9);
    // 面积 = 矩形 + 两个半圆（多边形近似略小）
    const area = Math.abs(signedArea(ring));
    expect(area).toBeLessThanOrEqual(30 + Math.PI * 1.5 * 1.5 + 1e-9);
    expect(area).toBeGreaterThan(30 + Math.PI * 1.5 * 1.5 * 0.97);
  });

  it("折线：外侧圆角、内侧斜接，轮廓每一点离中线都是半宽", () => {
    const line: Pt[] = [[0, 0], [10, 0], [10, 10], [20, 14]];
    const ring = pathOutline({ material: "dirt", pointsMm: line.map(([x, y]) => [x * 1000, y * 1000] as const), widthMm: 3000 }, ARC);
    for (const p of ring) expect(distToLine(p, line)).toBeCloseTo(1.5, 6);
    expect(pointInRing([5, 0], ring)).toBe(true);
    expect(pointInRing([10, 5], ring)).toBe(true);
    expect(pointInRing([5, 5], ring)).toBe(false);
  });

  it("只有一个点的路线退化成一个圆", () => {
    const ring = pathOutline({ material: "dirt", pointsMm: [[5000, 5000]], widthMm: 2000 }, ARC);
    expect(ring.length).toBeGreaterThanOrEqual(12);
    for (const p of ring) expect(Math.hypot(p[0] - 5, p[1] - 5)).toBeCloseTo(1, 9);
  });
});

describe("多边形工具", () => {
  const square: Pt[] = [[0, 0], [4, 0], [4, 4], [0, 4]];
  it("逆时针面积为正", () => {
    expect(signedArea(square)).toBeCloseTo(16, 9);
    expect(signedArea([...square].reverse())).toBeCloseTo(-16, 9);
  });
  it("点在多边形内", () => {
    expect(pointInRing([2, 2], square)).toBe(true);
    expect(pointInRing([5, 2], square)).toBe(false);
  });
});
