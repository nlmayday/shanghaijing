// P2-A18 护送：分身带 ENTITY_FLAG_ESCORT；EscortStateChanged 只私发给护送者，整条替换；换图（新的地图实例）时清掉。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EscortEnd, EscortState, EscortStateChangedSchema } from "../../gen/shj/v1/world_progress_pb";
import { EntityAppearanceSchema, EntityFlag } from "../../gen/shj/v1/world_pb";
import { createWorldStore } from "./store";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

const ev = (value: { case: string; value: unknown }) => ({ event: value }) as never;
const escort = (state: EscortState, over: Partial<{ abandonAtUnixMs: bigint; endReason: EscortEnd; checkpointsReached: number }> = {}) =>
  ev({ case: "escortStateChanged", value: create(EscortStateChangedSchema, { escortEntityId: 50n, escortId: "esc_sq101", mechanicEventId: "obj_1", state, checkpointCount: 3, ...over }) });

describe("护送状态", () => {
  it("分身按标记认出来", () => {
    const store = createWorldStore(TEST_PARAMS);
    const npc = create(EntityAppearanceSchema, { ...appearance(50n), flags: [EntityFlag.ESCORT] });
    store.applyEnvelope(snapshotEnvelope(100, [npc, appearance(51n)]), 0);
    expect(store.get().entities.get(50n)?.escort).toBe(true);
    expect(store.get().entities.get(51n)?.escort).toBe(false);
  });

  it("事件整条替换：开始、离太远倒计时、到达检查点、结束带原因", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(store.get().escort).toBeNull();
    store.applyEnvelope(updateEnvelope(101, { events: [escort(EscortState.FOLLOWING)] }), 50);
    expect(store.get().escort).toMatchObject({ escortEntityId: 50n, state: EscortState.FOLLOWING, abandonAtUnixMs: 0, checkpointsReached: 0, checkpointCount: 3 });
    store.applyEnvelope(updateEnvelope(102, { events: [escort(EscortState.FOLLOWING, { abandonAtUnixMs: 1_010_000n, checkpointsReached: 1 })] }), 100);
    expect(store.get().escort).toMatchObject({ abandonAtUnixMs: 1_010_000, checkpointsReached: 1 });
    store.applyEnvelope(updateEnvelope(103, { events: [escort(EscortState.ENDED, { endReason: EscortEnd.ESCORTER_DIED })] }), 150);
    expect(store.get().escort).toMatchObject({ state: EscortState.ENDED, endReason: EscortEnd.ESCORTER_DIED });
  });

  it("同一地图实例的重连快照保留护送状态，换了地图实例清掉（服务端不发离图事件）", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    store.applyEnvelope(updateEnvelope(101, { events: [escort(EscortState.WAITING)] }), 50);
    store.applyEnvelope(snapshotEnvelope(200, []), 100);
    expect(store.get().escort?.state).toBe(EscortState.WAITING);
    store.applyEnvelope(snapshotEnvelope(300, [], { mapInstanceId: "inst-2" }), 150);
    expect(store.get().escort).toBeNull();
  });
});
