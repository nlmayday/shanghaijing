import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { BossPhaseChangedSchema, ContributionHintSchema, RegionBossState, RegionBossWindowSchema } from "../../gen/shj/v1/world_loot_pb";
import { EntityAppearanceSchema, EntityFlag, EntityFlagsChangedSchema } from "../../gen/shj/v1/world_pb";
import { createWorldStore } from "./store";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

// P2-C15 接 A11（后端 2026-12-26）：首领阶段（公开事件 18）、本人贡献提示（私发事件 19）、妖王刷新窗口（快照 13 与事件 31）。
const ev = (value: { case: string; value: unknown }) => ({ event: value }) as never;
const win = (poolId: string, state: RegionBossState, opens = 0, closes = 0) => create(RegionBossWindowSchema, { poolId, monsterTemplateId: "m_boss", nameKey: "loc.monster.m_boss.name", state, opensAtUnixMs: BigInt(opens), closesAtUnixMs: BigInt(closes) });

describe("首领阶段", () => {
  it("按实体记当前阶段、阶段总数与触发血线；没有收到过的实体没有记录", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(store.get().bossPhases.size).toBe(0);
    const phase = create(BossPhaseChangedSchema, { entityId: 77n, phaseIndex: 2, phaseId: "boss_phase.2", phaseCount: 3, hpThresholdBps: 7000 });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ case: "bossPhaseChanged", value: phase })] }), 50);
    expect(store.get().bossPhases.get(77n)).toMatchObject({ phaseIndex: 2, phaseCount: 3, hpThresholdBps: 7000, phaseId: "boss_phase.2" });
  });
});

describe("本人贡献提示", () => {
  it("整条替换；快照前为 null", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(store.get().contribution).toBeNull();
    const hint = (bps: number, eligible: boolean) => ev({ case: "contributionHint", value: create(ContributionHintSchema, { monsterEntityId: 77n, eligible, contributionBps: bps, thresholdBps: 300 }) });
    store.applyEnvelope(updateEnvelope(101, { events: [hint(120, false)] }), 10);
    expect(store.get().contribution).toEqual({ monsterEntityId: 77n, eligible: false, contributionBps: 120, thresholdBps: 300 });
    store.applyEnvelope(updateEnvelope(102, { events: [hint(450, true)] }), 20);
    expect(store.get().contribution).toMatchObject({ eligible: true, contributionBps: 450 });
  });
});

describe("妖王刷新窗口", () => {
  it("快照整表给出，事件按 pool_id 替换", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [], { regionBossWindows: [win("pool_a", RegionBossState.ALIVE)] }), 0);
    expect([...store.get().regionBossWindows.values()].map((w) => [w.poolId, w.state])).toEqual([["pool_a", RegionBossState.ALIVE]]);
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ case: "regionBossWindow", value: win("pool_a", RegionBossState.RESPAWNING, 1000, 2000) })] }), 10);
    expect(store.get().regionBossWindows.get("pool_a")).toMatchObject({ state: RegionBossState.RESPAWNING, opensAtUnixMs: 1000, closesAtUnixMs: 2000, nameKey: "loc.monster.m_boss.name" });
  });
});

// P2-S07g（后端 2026-12-26）：外观带首领阶段血线与当前阶段（进视野就是实时值）、怪物战斗中标记 IN_COMBAT。
describe("S07g：首领阶段与战斗中标记", () => {
  const boss = (flags: EntityFlag[] = []) =>
    create(EntityAppearanceSchema, { ...appearance(77n, 1000, 1000), phaseThresholdsBps: [7000, 3500], phaseIndex: 1, flags });

  it("外观的阶段血线与当前阶段进实体；没有阶段的怪物为空与 0", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [boss(), appearance(5n, 0, 0)]), 0);
    expect(store.get().entities.get(77n)).toMatchObject({ phaseThresholdsBps: [7000, 3500], phaseIndex: 1 });
    expect(store.get().entities.get(5n)).toMatchObject({ phaseThresholdsBps: [], phaseIndex: 0 });
  });

  it("阶段切换事件同时改实体的当前阶段", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [boss()]), 0);
    const phase = create(BossPhaseChangedSchema, { entityId: 77n, phaseIndex: 2, phaseId: "p2", phaseCount: 3, hpThresholdBps: 7000 });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ case: "bossPhaseChanged", value: phase })] }), 10);
    expect(store.get().entities.get(77n)?.phaseIndex).toBe(2);
  });

  it("战斗中标记：外观带上即为真；标记变化事件更新", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [boss([EntityFlag.IN_COMBAT])]), 0);
    expect(store.get().entities.get(77n)?.inCombat).toBe(true);
    const changed = create(EntityFlagsChangedSchema, { entityId: 77n, flags: [EntityFlag.RETURNING] });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ case: "entityFlagsChanged", value: changed })] }), 10);
    expect(store.get().entities.get(77n)).toMatchObject({ inCombat: false, returning: true });
  });
});
