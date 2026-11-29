import { describe, expect, it } from "vitest";
import { aimGeometry } from "./aim-geometry";

const O = { x: 10, y: 20 };
const EAST = { x: 1, y: 0 };
const NORTH = { x: 0, y: 1 };

const dist = (a: { x: number; y: number }, b: { x: number; y: number }): number => Math.hypot(a.x - b.x, a.y - b.y);

describe("指向预览几何（尺寸取技能数据，不放大不缩小）", () => {
  it("单体技能没有预览", () => {
    expect(aimGeometry({ kind: "single" }, O, EAST, null)).toBeNull();
  });

  it("扇形：顶点在自己脚下，弧上的点都在半径上，张角等于下发的角度，朝向正确", () => {
    const g = aimGeometry({ kind: "sector", radiusM: 2.5, angleDeg: 90 }, O, NORTH, null)!;
    expect(g.closed).toBe(true);
    expect(g.points[0]).toEqual(O);
    const arc = g.points.slice(1);
    for (const p of arc) expect(dist(p, O)).toBeCloseTo(2.5, 6);
    const first = arc[0]!;
    const last = arc[arc.length - 1]!;
    const a1 = Math.atan2(first.y - O.y, first.x - O.x);
    const a2 = Math.atan2(last.y - O.y, last.x - O.x);
    expect(Math.abs(a1 - a2)).toBeCloseTo(Math.PI / 2, 6);
    // 朝北：弧的中点在正北方。
    const mid = arc[Math.floor(arc.length / 2)]!;
    expect(mid.x).toBeCloseTo(O.x, 1);
    expect(mid.y).toBeGreaterThan(O.y);
  });

  it("圆形：以自己为中心的技能画在脚下；落点技能画在落点上；半径等于下发值", () => {
    const self = aimGeometry({ kind: "circle", radiusM: 3 }, O, EAST, null)!;
    for (const p of self.points) expect(dist(p, O)).toBeCloseTo(3, 6);
    const ground = { x: 14, y: 20 };
    const placed = aimGeometry({ kind: "circle", radiusM: 2.5 }, O, EAST, ground)!;
    for (const p of placed.points) expect(dist(p, ground)).toBeCloseTo(2.5, 6);
  });

  it("矩形：一条短边中点在自己脚下，沿朝向延伸 length，宽 width", () => {
    const g = aimGeometry({ kind: "rect", lengthM: 6, widthM: 2 }, O, EAST, null)!;
    expect(g.closed).toBe(true);
    expect(g.points).toHaveLength(4);
    const xs = g.points.map((p) => p.x);
    const ys = g.points.map((p) => p.y);
    expect(Math.min(...xs)).toBeCloseTo(10, 6);
    expect(Math.max(...xs)).toBeCloseTo(16, 6);
    expect(Math.min(...ys)).toBeCloseTo(19, 6);
    expect(Math.max(...ys)).toBeCloseTo(21, 6);
  });

  it("直线位移：从自己脚下沿朝向走 length 的一条线，不闭合", () => {
    const g = aimGeometry({ kind: "dash", lengthM: 6 }, O, NORTH, null)!;
    expect(g.closed).toBe(false);
    expect(g.points).toHaveLength(2);
    expect(g.points[0]).toEqual(O);
    expect(g.points[1]?.x).toBeCloseTo(10, 6);
    expect(g.points[1]?.y).toBeCloseTo(26, 6);
  });
});
