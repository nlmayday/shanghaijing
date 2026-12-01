import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { AttributesSyncSchema, CastStartedSchema } from "../../gen/shj/v1/world_combat_pb";
import { CorrectionReason, MoveLockReason, MoveLockSyncSchema, PositionCorrectionSchema, WorldEventSchema } from "../../gen/shj/v1/world_pb";
import { createWorldStore } from "../../state/world";
import { SELF_ID, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "../../state/world/testing/fixtures";
import { bindPredictor } from "./bind";
import type { CorrectionInput, Predictor } from "./types";

const ev = (event: MessageInitShape<typeof WorldEventSchema>) => create(WorldEventSchema, event);

function spy() {
  const calls: string[] = [];
  const corrections: CorrectionInput[] = [];
  let speed = -1;
  let locked = false;
  const p: Predictor = {
    reset: (pos) => calls.push(`reset:${pos.xMm},${pos.yMm}`),
    setSpeed: (s) => {
      speed = s;
    },
    setLocked: (l) => {
      locked = l;
    },
    apply: () => undefined,
    flushNow: () => 0,
    tick: () => undefined,
    onCorrection: (c) => {
      calls.push("correction");
      corrections.push(c);
    },
    view: () => ({ position: { xMm: 0, yMm: 0 }, facingMdeg: 0 }),
    pendingCount: () => 0,
    corrections: () => [],
  };
  return { p, calls, corrections, speed: () => speed, locked: () => locked };
}

describe("预测器接状态层", () => {
  it("快照重置预测；移速取服务端下发的有效移速（effective_move_speed_mm_s），不读 MOVE_SPEED 属性", () => {
    const store = createWorldStore(TEST_PARAMS);
    const s = spy();
    bindPredictor(store, s.p, () => 0);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(s.calls).toEqual(["reset:5000,6000"]);
    expect(s.speed()).toBe(4200);
    // 属性重算：有效移速整体替换；面板里的 MOVE_SPEED 与预测无关。
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [ev({ event: { case: "attributesSync", value: create(AttributesSyncSchema, { panelVersion: 2n, stats: [{ statId: "MOVE_SPEED", value: 9999n }], effectiveMoveSpeedMmS: 3150n }) } })],
      }),
      10,
    );
    expect(s.speed()).toBe(3150);
    expect(store.get().self?.stats.get("MOVE_SPEED")).toBe(9999);
    expect(s.calls).toEqual(["reset:5000,6000"]); // 属性变化不重置
  });

  it("位置纠正走对账而不是重置，同一条纠正不重复处理", () => {
    const store = createWorldStore(TEST_PARAMS);
    const s = spy();
    bindPredictor(store, s.p, () => 0);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        correction: create(PositionCorrectionSchema, { position: { xMm: 7, yMm: 8 }, reason: CorrectionReason.BLOCKED, lastAcceptedSeq: 3 }),
      }),
      10,
    );
    store.applyEnvelope(updateEnvelope(102, {}), 20);
    expect(s.calls).toEqual(["reset:5000,6000", "correction"]);
    expect(s.corrections[0]).toMatchObject({ reason: CorrectionReason.BLOCKED, lastAcceptedSeq: 3, tick: 101, position: { xMm: 7, yMm: 8 } });
  });

  it("服务端下发的移动锁定（硬控）锁住预测，解除后解锁（DEC-2026-120①）", () => {
    const store = createWorldStore(TEST_PARAMS);
    const s = spy();
    bindPredictor(store, s.p, () => 0);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    const sync = (reasons: MoveLockReason[]) => ev({ event: { case: "moveLockSync", value: create(MoveLockSyncSchema, { reasons }) } });
    store.applyEnvelope(updateEnvelope(101, { events: [sync([MoveLockReason.HARD_CONTROL])] }), 10);
    expect(s.locked()).toBe(true);
    store.applyEnvelope(updateEnvelope(102, { events: [sync([])] }), 20);
    expect(s.locked()).toBe(false);
  });

  it("施法期间锁定移动预测，施法结束解锁", () => {
    const store = createWorldStore(TEST_PARAMS);
    const s = spy();
    bindPredictor(store, s.p, () => 0);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(s.locked()).toBe(false);
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [ev({ event: { case: "castStarted", value: create(CastStartedSchema, { rootEventId: 1n, casterEntityId: SELF_ID, windupMs: 500 }) } })],
      }),
      10,
    );
    expect(s.locked()).toBe(true);
  });
});
