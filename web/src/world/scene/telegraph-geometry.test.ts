import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ShapeKind, WarningShapeSchema, type WarningShape } from "../../gen/shj/v1/world_combat_pb";
import config from "../render-config.json";
import { countdownShape, telegraphGeometry } from "./telegraph-geometry";

interface Init {
  readonly kind?: ShapeKind;
  readonly radiusMm?: number;
  readonly lengthMm?: number;
  readonly widthMm?: number;
  readonly angleMdeg?: number;
  readonly facing?: number;
}

const warn = (init: Init): WarningShape =>
  create(WarningShapeSchema, {
    kind: init.kind ?? ShapeKind.CIRCLE,
    origin: { xMm: 10_000, yMm: 20_000 },
    facing: { angleMdeg: init.facing ?? 0 },
    radiusMm: init.radiusMm ?? 0,
    lengthMm: init.lengthMm ?? 0,
    widthMm: init.widthMm ?? 0,
    angleMdeg: init.angleMdeg ?? 0,
  });

const O = { x: 10, y: 20 };
const dist = (a: { x: number; y: number }, b: { x: number; y: number }): number => Math.hypot(a.x - b.x, a.y - b.y);

describe("预警几何：形状、朝向、尺寸原样取服务端值，不放大不缩小", () => {
  it("圆形：圆心在 origin，半径等于 radius_mm", () => {
    const g = telegraphGeometry(warn({ kind: ShapeKind.CIRCLE, radiusMm: 6000 }), null)!;
    expect(g.closed).toBe(true);
    for (const p of g.points) expect(dist(p, O)).toBeCloseTo(6, 6);
  });

  it("圆形的圆心就是 origin，不是目标位置", () => {
    const g = telegraphGeometry(warn({ kind: ShapeKind.CIRCLE, radiusMm: 3000 }), { x: 99, y: 99 })!;
    const cx = g.points.reduce((s, p) => s + p.x, 0) / g.points.length;
    const cy = g.points.reduce((s, p) => s + p.y, 0) / g.points.length;
    expect(cx).toBeCloseTo(O.x, 3);
    expect(cy).toBeCloseTo(O.y, 3);
  });

  it("扇形：顶点在 origin，弧半径等于 radius_mm，全角等于 angle_mdeg，朝向取 facing（90000 为正北）", () => {
    const g = telegraphGeometry(warn({ kind: ShapeKind.SECTOR, radiusMm: 5000, angleMdeg: 120_000, facing: 90_000 }), null)!;
    expect(g.points[0]).toEqual(O);
    const arc = g.points.slice(1);
    for (const p of arc) expect(dist(p, O)).toBeCloseTo(5, 6);
    const ang = (p: { x: number; y: number }): number => Math.atan2(p.y - O.y, p.x - O.x);
    expect(Math.abs(ang(arc[0]!) - ang(arc[arc.length - 1]!))).toBeCloseTo((120 * Math.PI) / 180, 6);
    const mid = arc[Math.floor(arc.length / 2)]!;
    expect(mid.x).toBeCloseTo(O.x, 1);
    expect(mid.y).toBeGreaterThan(O.y + 4);
  });

  it("矩形：一条短边的中点在 origin，沿 facing 延伸 length_mm，宽 width_mm", () => {
    const g = telegraphGeometry(warn({ kind: ShapeKind.RECT, lengthMm: 8000, widthMm: 2000, facing: 0 }), null)!;
    expect(g.points).toHaveLength(4);
    const xs = g.points.map((p) => p.x);
    const ys = g.points.map((p) => p.y);
    expect(Math.min(...xs)).toBeCloseTo(10, 6);
    expect(Math.max(...xs)).toBeCloseTo(18, 6);
    expect(Math.min(...ys)).toBeCloseTo(19, 6);
    expect(Math.max(...ys)).toBeCloseTo(21, 6);
  });

  it("尺寸线性：服务端给的半径翻倍，几何半径恰好翻倍，没有任何额外系数", () => {
    const a = telegraphGeometry(warn({ kind: ShapeKind.CIRCLE, radiusMm: 2500 }), null)!;
    const b = telegraphGeometry(warn({ kind: ShapeKind.CIRCLE, radiusMm: 5000 }), null)!;
    expect(dist(b.points[0]!, O) / dist(a.points[0]!, O)).toBeCloseTo(2, 9);
  });

  it("单体：在目标脚下画一圈标记，半径取渲染配置；没有目标位置时不画", () => {
    const single = warn({ kind: ShapeKind.SINGLE });
    const g = telegraphGeometry(single, { x: 3, y: 4 })!;
    for (const p of g.points) expect(dist(p, { x: 3, y: 4 })).toBeCloseTo(config.telegraph.singleRingRadiusM, 6);
    expect(telegraphGeometry(single, null)).toBeNull();
  });

  it("未指定的形状种类不画", () => {
    expect(telegraphGeometry(warn({ kind: ShapeKind.UNSPECIFIED }), null)).toBeNull();
  });
});

// P2-C15 预警倒计时：同一个形状按前摇进度从起点长到满（半径与长度随进度，宽度与角度不变），画在轮廓里面。
describe("countdownShape", () => {
  const base = create(WarningShapeSchema, { kind: ShapeKind.RECT, origin: { xMm: 1000, yMm: 2000 }, radiusMm: 4000, lengthMm: 6000, widthMm: 2000, angleMdeg: 90_000 });

  it("半径与长度按进度缩放（向下取整毫米），宽度、角度、原点不变", () => {
    const s = countdownShape(base, 0.5)!;
    expect(s.radiusMm).toBe(2000);
    expect(s.lengthMm).toBe(3000);
    expect(s.widthMm).toBe(2000);
    expect(s.angleMdeg).toBe(90_000);
    expect(s.origin).toEqual(base.origin);
  });

  it("进度夹在 0 到 1；进度为 0 时没有倒计时形状", () => {
    expect(countdownShape(base, 1.7)!.lengthMm).toBe(6000);
    expect(countdownShape(base, 0)).toBeNull();
    expect(countdownShape(base, -1)).toBeNull();
  });

  it("单体预警没有范围，不画倒计时", () => {
    expect(countdownShape({ ...base, kind: ShapeKind.SINGLE }, 0.5)).toBeNull();
  });
});
