// C12 客户端预备（总指挥 2026-12-26）：持续地面区域。按与后端商定的草案：GroundAreaUpsert（34）、GroundAreaRemoved（35）、
// WorldSnapshot.ground_areas（14）；按 area_id 覆盖，敌我变化时服务端重发 upsert；随可见范围增删；
// 风缚场一次产生两块区域、共用 root_event_id，分开下发，客户端按根事件合在一起画。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { GroundAreaKind, GroundAreaSchema, GroundAreaStance, WarningShapeSchema } from "../gen/shj/v1/world_combat_pb";
import { groundAreaFromProto, groundAreaViews, groundAreaViewsOf, removeGroundArea, replaceGroundAreas, upsertGroundArea, type GroundArea } from "./ground-areas";

const shape = create(WarningShapeSchema, { origin: { xMm: 1000, yMm: 2000 }, radiusMm: 3000 });
const area = (id: bigint, over: Partial<GroundArea> = {}): GroundArea => ({
  areaId: id,
  casterEntityId: 5n,
  skillId: "wly_f1",
  effectId: "eff_wind",
  shape,
  startedAtUnixMs: 1000,
  expiresAtUnixMs: 5000,
  kind: "slow",
  stance: "hostile",
  rootEventId: 77n,
  tickIntervalMs: 500,
  ...over,
});

describe("持续地面区域：状态", () => {
  it("新增与覆盖按 area_id；敌我变了重发 upsert 时换成新的；不改原来的表", () => {
    const empty = new Map<bigint, GroundArea>();
    const one = upsertGroundArea(empty, area(1n));
    const turned = upsertGroundArea(one, area(1n, { stance: "friendly" }));
    expect(empty.size).toBe(0);
    expect(one.get(1n)?.stance).toBe("hostile");
    expect(turned.get(1n)?.stance).toBe("friendly");
    expect(turned.size).toBe(1);
  });

  it("移除按 area_id（到期、取消、离开可见范围都一样去掉）；不存在的 id 原样返回", () => {
    const two = upsertGroundArea(upsertGroundArea(new Map(), area(1n)), area(2n));
    const left = removeGroundArea(two, 1n);
    expect([...left.keys()]).toEqual([2n]);
    expect(removeGroundArea(left, 9n)).toBe(left);
  });

  it("快照整体替换（进图、换线）", () => {
    const old = upsertGroundArea(new Map(), area(1n));
    expect([...replaceGroundAreas([area(3n), area(4n)]).keys()]).toEqual([3n, 4n]);
    expect(old.size).toBe(1);
  });
});

describe("持续地面区域：画哪些", () => {
  it("只画已开始、未到期的；进度按开始到到期算，剩余时间按服务端时钟", () => {
    const areas = replaceGroundAreas([area(1n), area(2n, { startedAtUnixMs: 4000 }), area(3n, { expiresAtUnixMs: 2000 })]);
    const views = groundAreaViews(areas, 3000);
    expect(views.map((v) => v.areaId)).toEqual([1n]);
    expect(views[0]).toMatchObject({ progress: 0.5, remainingMs: 2000, elapsedMs: 2000, tickIntervalMs: 500, stance: "hostile", kind: "slow" });
  });

  it("同一根事件的几块区域相邻排列（风缚场两块合在一起画），根事件内按 area_id 排", () => {
    const areas = replaceGroundAreas([area(5n, { rootEventId: 1n }), area(2n, { rootEventId: 77n }), area(4n, { rootEventId: 1n }), area(3n, { rootEventId: 77n })]);
    expect(groundAreaViews(areas, 3000).map((v) => [v.rootEventId, v.areaId])).toEqual([
      [1n, 4n],
      [1n, 5n],
      [77n, 2n],
      [77n, 3n],
    ]);
  });

  it("服务端时钟未知时不画（避免把过期区域留在地上）", () => {
    expect(groundAreaViews(replaceGroundAreas([area(1n)]), null)).toEqual([]);
  });
});

// P2-C12 接线（proto 6aa8da07）：世界状态里存协议的 GroundArea，画之前换成客户端形状。
describe("持续地面区域：协议换算", () => {
  it("种类、敌我换成客户端字符串，时刻换成数字毫秒", () => {
    const p = create(GroundAreaSchema, { areaId: 4n, casterEntityId: 9n, skillId: "wly_f1", effectId: "eff_wind", shape, startedAtUnixMs: 1000n, expiresAtUnixMs: 6000n, kind: GroundAreaKind.SLOW, stance: GroundAreaStance.FRIENDLY, rootEventId: 3n, tickIntervalMs: 500 });
    expect(groundAreaFromProto(p)).toEqual({ areaId: 4n, casterEntityId: 9n, skillId: "wly_f1", effectId: "eff_wind", shape, startedAtUnixMs: 1000, expiresAtUnixMs: 6000, kind: "slow", stance: "friendly", rootEventId: 3n, tickIntervalMs: 500 });
  });

  it("没见过的种类按 unspecified、敌我按 unknown；没有形状给空形状", () => {
    const p = create(GroundAreaSchema, { areaId: 1n, kind: 99 as GroundAreaKind, stance: 99 as GroundAreaStance });
    const a = groundAreaFromProto(p);
    expect([a.kind, a.stance]).toEqual(["unspecified", "unknown"]);
    expect(a.shape.radiusMm).toBe(0);
  });

  it("协议表直接取当前该画的区域", () => {
    const p = create(GroundAreaSchema, { areaId: 1n, shape, startedAtUnixMs: 1000n, expiresAtUnixMs: 5000n, kind: GroundAreaKind.DAMAGE, stance: GroundAreaStance.HOSTILE });
    expect(groundAreaViewsOf(new Map([[1n, p]]), 3000).map((v) => [v.areaId, v.stance, v.progress])).toEqual([[1n, "hostile", 0.5]]);
    expect(groundAreaViewsOf(new Map([[1n, p]]), 6000)).toEqual([]);
  });
});
