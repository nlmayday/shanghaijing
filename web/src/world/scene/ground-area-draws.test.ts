// P2-C12：持续地面区域的绘制数据。形状与技能预警同一套几何（telegraphGeometry），颜色按敌我（ground-area-style）。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ShapeKind, WarningShapeSchema } from "../../gen/shj/v1/world_combat_pb";
import config from "../render-config.json";
import type { GroundAreaView } from "../ground-areas";
import { groundAreaDraws } from "./ground-area-draws";

const PALETTE = { hostile: 0xff0000, friendly: 0x00ff00, neutral: 0x888888, cue: { fx_zone_poison_field: 0x99cc33 } };
const view = (stance: GroundAreaView["stance"], kind = ShapeKind.CIRCLE, over: Partial<GroundAreaView> = {}): GroundAreaView => ({
  areaId: 1n,
  rootEventId: 1n,
  casterEntityId: 2n,
  shape: create(WarningShapeSchema, { kind, origin: { xMm: 10_000, yMm: 20_000 }, radiusMm: 3000 }),
  kind: "damage",
  stance,
  progress: 0.2,
  remainingMs: 4000,
  elapsedMs: 1000,
  tickIntervalMs: 0,
  ...over,
});
const A = config.groundAreas;
const dist = (p: { x: number; y: number }): number => Math.hypot(p.x - 10, p.y - 20);

describe("持续地面区域绘制数据", () => {
  it("圆形区域给闭合多边形，敌方用敌方色并叠斜纹", () => {
    const [d] = groundAreaDraws([view("hostile")], PALETTE);
    expect(d?.geometry.closed).toBe(true);
    expect(d?.style).toMatchObject({ color: 0xff0000, pattern: "hatch" });
  });

  it("友方、中立各用自己的颜色，不叠斜纹", () => {
    const draws = groundAreaDraws([view("friendly"), view("neutral")], PALETTE);
    expect(draws.map((d) => [d.style.color, d.style.pattern])).toEqual([[0x00ff00, "none"], [0x888888, "none"]]);
  });

  it("区域形状带表现键（shape.cue_id）时按表现键着色：毒雾标记区（kind SLOW）画成毒雾，不是减速点阵", () => {
    const shape = create(WarningShapeSchema, { kind: ShapeKind.CIRCLE, origin: { xMm: 10_000, yMm: 20_000 }, radiusMm: 3000, cueId: "fx_zone_poison_field" });
    const [d] = groundAreaDraws([view("hostile", ShapeKind.CIRCLE, { kind: "slow", shape })], PALETTE);
    expect(d?.style).toMatchObject({ color: 0x99cc33, pattern: "hatch" });
  });

  it("没有范围的形状（单体）不画", () => {
    expect(groundAreaDraws([view("hostile", ShapeKind.SINGLE)], PALETTE)).toEqual([]);
  });

  // 总指挥 2026-12-29：持续时间按 expires_at 画收缩环或淡出；有跳动间隔的每跳轻脉冲；同根多块叠放不糊；强度低于技能预警。
  it("收缩环：按剩余比例从外沿向中心收，开始时与外沿重合，快到期时接近中心", () => {
    const [early] = groundAreaDraws([view("hostile", ShapeKind.CIRCLE, { progress: 0 })], PALETTE);
    const [late] = groundAreaDraws([view("hostile", ShapeKind.CIRCLE, { progress: 0.75 })], PALETTE);
    expect(dist(early?.ring?.points[0] ?? { x: 0, y: 0 })).toBeCloseTo(3, 3);
    expect(dist(late?.ring?.points[0] ?? { x: 0, y: 0 })).toBeCloseTo(0.75, 3);
  });

  it("最后 fadeOutMs 内按剩余时间淡出，之前不淡", () => {
    const [full] = groundAreaDraws([view("hostile", ShapeKind.CIRCLE, { remainingMs: A.fadeOutMs * 2 })], PALETTE);
    const [half] = groundAreaDraws([view("hostile", ShapeKind.CIRCLE, { remainingMs: A.fadeOutMs / 2 })], PALETTE);
    expect(full?.alpha).toBe(1);
    expect(half?.alpha).toBeCloseTo(0.5, 5);
  });

  it("有跳动间隔：每跳之后 pulseMs 内填充轻微变亮并回落，没有间隔不脉冲", () => {
    const at = (elapsedMs: number, tickIntervalMs: number): number => groundAreaDraws([view("hostile", ShapeKind.CIRCLE, { elapsedMs, tickIntervalMs })], PALETTE)[0]?.fillAlpha ?? 0;
    expect(at(1000, 1000)).toBeCloseTo(A.fillAlpha * (1 + A.pulseGain), 5);
    expect(at(1000 + A.pulseMs / 2, 1000)).toBeCloseTo(A.fillAlpha * (1 + A.pulseGain / 2), 5);
    expect(at(1000 + A.pulseMs + 1, 1000)).toBeCloseTo(A.fillAlpha, 5);
    expect(at(1000, 0)).toBeCloseTo(A.fillAlpha, 5);
  });

  it("同一根事件的几块区域（风缚场伤害区加减速区）：填充按块数分摊，叠起来不比单块浓；纹理各自保留", () => {
    const dmg = view("hostile", ShapeKind.CIRCLE, { areaId: 1n, rootEventId: 9n, kind: "damage" });
    const slow = view("hostile", ShapeKind.CIRCLE, { areaId: 2n, rootEventId: 9n, kind: "slow" });
    const other = view("hostile", ShapeKind.CIRCLE, { areaId: 3n, rootEventId: 10n });
    const draws = groundAreaDraws([dmg, slow, other], PALETTE);
    expect(draws.map((d) => d.fillAlpha)).toEqual([A.fillAlpha / 2, A.fillAlpha / 2, A.fillAlpha]);
    expect(draws.map((d) => d.style.pattern)).toEqual(["hatch", "dots", "hatch"]);
  });

  it("同一根事件只画一圈收缩环（第一块），其余块不再各画一圈，免得同心圈堆在一起", () => {
    const dmg = view("hostile", ShapeKind.CIRCLE, { areaId: 1n, rootEventId: 9n, kind: "damage" });
    const slow = view("hostile", ShapeKind.CIRCLE, { areaId: 2n, rootEventId: 9n, kind: "slow" });
    const other = view("hostile", ShapeKind.CIRCLE, { areaId: 3n, rootEventId: 10n });
    expect(groundAreaDraws([dmg, slow, other], PALETTE).map((d) => d.ring !== null)).toEqual([true, false, true]);
  });
});

