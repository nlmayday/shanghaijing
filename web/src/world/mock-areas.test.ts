// 开发预览 #/world?mock=1&areas=1：在自己身边摆出四种持续地面区域（敌方毒雾、友方治疗、风缚场伤害区加减速区同根），
// 毒雾与生息阵等丹修 F03 才能实放，先用这里看样式（总指挥 2026-12-29）。
import { describe, expect, it } from "vitest";
import { GroundAreaKind, GroundAreaStance, ShapeKind } from "../gen/shj/v1/world_combat_pb";
import { areasFromHash, mockGroundAreas } from "./mock-areas";

describe("开发预览的地面区域", () => {
  it("URL 带 areas=1 才摆", () => {
    expect(areasFromHash("#/world?mock=1&areas=1")).toBe(true);
    expect(areasFromHash("#/world?mock=1")).toBe(false);
  });

  it("四块区域：敌方伤害、友方治疗、同根的敌方伤害与减速；都在自己附近，按给的时刻开始、持续一轮", () => {
    const areas = mockGroundAreas({ xMm: 10_000, yMm: 10_000 }, 5000, 8000);
    expect(areas.slice(0, 4).map((a) => [a.kind, a.stance])).toEqual([
      [GroundAreaKind.DAMAGE, GroundAreaStance.HOSTILE],
      [GroundAreaKind.HEAL, GroundAreaStance.FRIENDLY],
      [GroundAreaKind.DAMAGE, GroundAreaStance.HOSTILE],
      [GroundAreaKind.SLOW, GroundAreaStance.HOSTILE],
    ]);
    expect(new Set(areas.map((a) => a.areaId)).size).toBe(areas.length);
    expect(areas[2]?.rootEventId).toBe(areas[3]?.rootEventId);
    expect(areas[0]?.rootEventId).not.toBe(areas[2]?.rootEventId);
    for (const a of areas) {
      expect(a.shape?.kind).toBe(ShapeKind.CIRCLE);
      expect(Math.hypot((a.shape?.origin?.xMm ?? 0) - 10_000, (a.shape?.origin?.yMm ?? 0) - 10_000)).toBeLessThan(8000);
      expect(Number(a.startedAtUnixMs)).toBe(5000);
      expect(Number(a.expiresAtUnixMs)).toBe(13_000);
    }
    expect(areas.filter((a) => a.tickIntervalMs > 0).length).toBeGreaterThan(0);
  });

  // 总指挥 2026-12-30：腐灵毒雾的毒雾标记区（服务端 kind 发 SLOW、shape.cue_id 填 fx_zone_poison_field）与普通减速区并排，同一视角对比。
  it("再摆一对并排的同种类（减速）区域：一块带毒雾表现键，一块不带", () => {
    const areas = mockGroundAreas({ xMm: 10_000, yMm: 10_000 }, 5000, 8000);
    const [fog, slow] = areas.slice(4);
    expect([fog?.kind, slow?.kind]).toEqual([GroundAreaKind.SLOW, GroundAreaKind.SLOW]);
    expect(fog?.shape?.cueId).toBe("fx_zone_poison_field");
    expect(slow?.shape?.cueId).toBe("");
    expect(fog?.shape?.radiusMm).toBe(slow?.shape?.radiusMm);
    expect(fog?.shape?.origin?.yMm).toBe(slow?.shape?.origin?.yMm);
    expect(fog?.rootEventId).not.toBe(slow?.rootEventId);
  });
});

