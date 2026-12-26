import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { GroundAreaKind, GroundAreaRemoveReason, GroundAreaRemovedSchema, GroundAreaSchema, GroundAreaStance, SkillRecastWindowSchema } from "../../gen/shj/v1/world_combat_pb";
import { EntityAppearanceSchema } from "../../gen/shj/v1/world_pb";
import { createWorldStore } from "./store";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

// P2-C12 接线（后端 2026-12-26 proto 6aa8da07）：持续地面区域（快照 14、事件 34/35）、二段释放窗口（SelfState 40、事件 36）、
// 实体敌我（EntityAppearance 25，关系变化时服务端把完整外观重放进 entered）。
const ev = (value: { case: string; value: unknown }) => ({ event: value }) as never;
const area = (areaId: bigint, stance = GroundAreaStance.HOSTILE) =>
  create(GroundAreaSchema, { areaId, casterEntityId: 9n, skillId: "skl_z", kind: GroundAreaKind.DAMAGE, stance, startedAtUnixMs: 1000n, expiresAtUnixMs: 5000n, rootEventId: 3n });

describe("持续地面区域", () => {
  it("快照整表给出；upsert 按 area_id 覆盖，removed 去掉", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [], { groundAreas: [area(1n)] }), 0);
    expect([...store.get().groundAreas.keys()]).toEqual([1n]);
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ case: "groundAreaUpsert", value: area(1n, GroundAreaStance.FRIENDLY) }), ev({ case: "groundAreaUpsert", value: area(2n) })] }), 10);
    expect(store.get().groundAreas.get(1n)?.stance).toBe(GroundAreaStance.FRIENDLY);
    expect(store.get().groundAreas.size).toBe(2);
    const removed = create(GroundAreaRemovedSchema, { areaId: 1n, reason: GroundAreaRemoveReason.EXPIRED });
    store.applyEnvelope(updateEnvelope(102, { events: [ev({ case: "groundAreaRemoved", value: removed })] }), 20);
    expect([...store.get().groundAreas.keys()]).toEqual([2n]);
  });

  it("新快照整表替换，旧区域不保留", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [], { groundAreas: [area(1n)] }), 0);
    store.applyEnvelope(snapshotEnvelope(200, []), 10);
    expect(store.get().groundAreas.size).toBe(0);
  });
});

describe("二段释放窗口", () => {
  it("SelfState 给出仍开着的窗口；事件打开或更新，到期时刻为 0 表示关闭", () => {
    const store = createWorldStore(TEST_PARAMS);
    const self = snapshotEnvelope(100, []);
    const snap = self.payload.value as { self: { recastWindows: unknown[] } };
    snap.self.recastWindows = [create(SkillRecastWindowSchema, { skillId: "wly_f2", expiresAtUnixMs: 9000n })];
    store.applyEnvelope(self, 0);
    expect(store.get().self?.recastWindows.get("wly_f2")).toBe(9000);
    const win = (skillId: string, at: bigint) => ev({ case: "skillRecastWindow", value: create(SkillRecastWindowSchema, { skillId, expiresAtUnixMs: at }) });
    store.applyEnvelope(updateEnvelope(101, { events: [win("skl_b", 12000n)] }), 10);
    expect(store.get().self?.recastWindows.get("skl_b")).toBe(12000);
    store.applyEnvelope(updateEnvelope(102, { events: [win("wly_f2", 0n)] }), 20);
    expect(store.get().self?.recastWindows.has("wly_f2")).toBe(false);
    expect(store.get().self?.recastWindows.has("skl_b")).toBe(true);
  });

  it("旧服务端没有窗口字段：表为空", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(store.get().self?.recastWindows.size).toBe(0);
  });
});

describe("实体敌我", () => {
  it("外观的 stance 进实体；关系变化时 entered 里的完整外观覆盖", () => {
    const store = createWorldStore(TEST_PARAMS);
    const looks = (stance: GroundAreaStance) => create(EntityAppearanceSchema, { ...appearance(7n, 1000, 1000), stance });
    store.applyEnvelope(snapshotEnvelope(100, [looks(GroundAreaStance.HOSTILE), appearance(8n)]), 0);
    expect(store.get().entities.get(7n)?.stance).toBe(GroundAreaStance.HOSTILE);
    expect(store.get().entities.get(8n)?.stance).toBe(GroundAreaStance.UNSPECIFIED);
    store.applyEnvelope(updateEnvelope(101, { entered: [looks(GroundAreaStance.FRIENDLY)] }), 10);
    expect(store.get().entities.get(7n)?.stance).toBe(GroundAreaStance.FRIENDLY);
  });
});
