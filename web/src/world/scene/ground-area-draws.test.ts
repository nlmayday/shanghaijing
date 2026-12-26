// P2-C12：持续地面区域的绘制数据。形状与技能预警同一套几何（telegraphGeometry），颜色按敌我（ground-area-style）。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ShapeKind, WarningShapeSchema } from "../../gen/shj/v1/world_combat_pb";
import type { GroundAreaView } from "../ground-areas";
import { groundAreaDraws } from "./ground-area-draws";

const PALETTE = { hostile: 0xff0000, friendly: 0x00ff00, neutral: 0x888888 };
const view = (stance: GroundAreaView["stance"], kind = ShapeKind.CIRCLE): GroundAreaView => ({
  areaId: 1n,
  rootEventId: 1n,
  casterEntityId: 2n,
  shape: create(WarningShapeSchema, { kind, origin: { xMm: 10_000, yMm: 20_000 }, radiusMm: 3000 }),
  kind: "damage",
  stance,
  progress: 0.2,
  remainingMs: 4000,
});

describe("持续地面区域绘制数据", () => {
  it("圆形区域给闭合多边形，敌方用敌方色并叠斜纹", () => {
    const [d] = groundAreaDraws([view("hostile")], PALETTE);
    expect(d?.geometry.closed).toBe(true);
    expect(d?.style).toMatchObject({ color: 0xff0000, hatched: true });
  });

  it("友方、中立各用自己的颜色，不叠斜纹", () => {
    const draws = groundAreaDraws([view("friendly"), view("neutral")], PALETTE);
    expect(draws.map((d) => [d.style.color, d.style.hatched])).toEqual([[0x00ff00, false], [0x888888, false]]);
  });

  it("没有范围的形状（单体）不画", () => {
    expect(groundAreaDraws([view("hostile", ShapeKind.SINGLE)], PALETTE)).toEqual([]);
  });
});
