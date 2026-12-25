import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { BossPhaseChangedSchema, ContributionHintSchema, RegionBossState, RegionBossWindowSchema } from "../../gen/shj/v1/world_loot_pb";
import { createWorldStore } from "./store";
import { snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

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
