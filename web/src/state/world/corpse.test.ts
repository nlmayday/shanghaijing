// 怪物尸体（P2-C21 死亡动作验收）：服务端在怪物死亡的同一 tick 发 EntityDied 并以 LEAVE_REASON_DIED 移除它。
// 客户端把它留作只用于画面的尸体 corpseLingerMs，好播完死亡动作并停在躺地帧；不可选中（lifeState 非存活），到时再移除。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EntityDiedSchema, LifeState } from "../../gen/shj/v1/world_combat_pb";
import { EntityLeftSchema, LeaveReason, WorldEventSchema } from "../../gen/shj/v1/world_pb";
import config from "./interp-config.json";
import { createWorldStore } from "./store";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

const TICK_HZ = 20;
const lingerTicks = Math.ceil((config.corpseLingerMs * TICK_HZ) / 1000);

function died(id: bigint) {
  return {
    left: [create(EntityLeftSchema, { entityId: id, reason: LeaveReason.DIED })],
    events: [create(WorldEventSchema, { event: { case: "entityDied", value: create(EntityDiedSchema, { entityId: id, lifeState: LifeState.DEATH_COMMITTED }) } })],
  };
}

function setup() {
  const store = createWorldStore(TEST_PARAMS);
  store.applyEnvelope(snapshotEnvelope(1, [appearance(7n), appearance(8n)]), 0);
  let tick = 1;
  const step = (init = {}) => {
    tick += 1;
    store.applyEnvelope(updateEnvelope(tick, init), tick * 50);
  };
  return { store, step, tick: () => tick };
}

describe("怪物死亡后留下尸体", () => {
  it("以 DIED 离开的怪物留在实体表里：死亡状态、生命 0，不再算存活", () => {
    const { store, step } = setup();
    step(died(7n));
    const e = store.get().entities.get(7n);
    expect(e?.lifeState).toBe(LifeState.DEATH_COMMITTED);
    expect(e?.hp).toBe(0);
  });

  it("没跟着死亡事件时也按死亡处理（不当成存活）", () => {
    const { store, step } = setup();
    step({ left: [create(EntityLeftSchema, { entityId: 7n, reason: LeaveReason.DIED })] });
    const e = store.get().entities.get(7n);
    expect(e).toBeDefined();
    expect(e?.lifeState).not.toBe(LifeState.ALIVE);
  });

  it("停留 corpseLingerMs（按快照的 tick 频率换算）后移除", () => {
    expect(config.corpseLingerMs).toBeGreaterThanOrEqual(2000);
    const { store, step } = setup();
    step(died(7n));
    for (let i = 1; i < lingerTicks; i += 1) step();
    expect(store.get().entities.has(7n)).toBe(true);
    step();
    expect(store.get().entities.has(7n)).toBe(false);
    expect(store.get().entities.has(8n)).toBe(true);
  });

  it("走出视野等其他原因照旧立即移除", () => {
    const { store, step } = setup();
    step({ left: [create(EntityLeftSchema, { entityId: 8n, reason: LeaveReason.OUT_OF_RANGE })] });
    expect(store.get().entities.has(8n)).toBe(false);
  });

  it("新快照不带旧尸体", () => {
    const { store, step, tick } = setup();
    step(died(7n));
    store.applyEnvelope(snapshotEnvelope(tick() + 1, [appearance(8n)]), 1000);
    expect(store.get().entities.has(7n)).toBe(false);
  });

  it("同一 ID 重新进入视野时按新实体处理，旧尸体的到期不会把它移除", () => {
    const { store, step } = setup();
    step(died(7n));
    step({ entered: [appearance(7n)] });
    for (let i = 0; i < lingerTicks + 2; i += 1) step();
    expect(store.get().entities.get(7n)?.lifeState).toBe(LifeState.ALIVE);
  });
});
