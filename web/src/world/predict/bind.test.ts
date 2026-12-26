import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { AttributesSyncSchema, CastStartedSchema } from "../../gen/shj/v1/world_combat_pb";
import { CorrectionReason, MoveLockReason, MoveLockSyncSchema, PositionCorrectionSchema, SelfStateSchema, WorldEventSchema } from "../../gen/shj/v1/world_pb";
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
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
    sends: () => [],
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

  // 5.4 米 DRIFT 排查（总指挥 2026-12-02，后端登记的客户端方向一）：是否锁移动只看服务端下发的锁定原因
  // （DEC-2026-120①：空表示可以移动）。客户端不再因为收到 CastStarted 自己判定锁定——普攻等不锁移动的施法、
  // 或施法结束事件晚到时，客户端停住预测并扣住转向与停步消息，服务端照原方向继续走，差出一段后被拉回。
  it("收到施法开始但服务端没下发锁定原因：不锁预测", () => {
    const store = createWorldStore(TEST_PARAMS);
    const s = spy();
    bindPredictor(store, s.p, () => 0);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [ev({ event: { case: "castStarted", value: create(CastStartedSchema, { rootEventId: 1n, casterEntityId: SELF_ID, windupMs: 500 }) } })],
      }),
      10,
    );
    expect(s.locked()).toBe(false);
  });

  it("服务端下发施法锁定原因（CASTING）时锁预测，清空后解锁", () => {
    const store = createWorldStore(TEST_PARAMS);
    const s = spy();
    bindPredictor(store, s.p, () => 0);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    const sync = (reasons: MoveLockReason[]) => ev({ event: { case: "moveLockSync", value: create(MoveLockSyncSchema, { reasons }) } });
    store.applyEnvelope(updateEnvelope(101, { events: [sync([MoveLockReason.CASTING])] }), 10);
    expect(s.locked()).toBe(true);
    store.applyEnvelope(updateEnvelope(102, { events: [sync([])] }), 20);
    expect(s.locked()).toBe(false);
  });

  // 服务端收到移动意图会先放掉进行中的普攻（scene/feel.go moved → cast.Machine.Release，只收普攻），再判锁；
  // 所以普攻的施法锁不压移动，压了服务端收不到移动、要等普攻打完才动（躲技能起步慢，总指挥 2026-12-26）。
  // 技能的施法锁、控制锁照旧锁住（服务端会拒并以 ACTION_LOCKED 拉回）。
  describe("普攻的施法锁不压移动", () => {
    const BASIC = "qmj_a0";
    const setup = () => {
      const store = createWorldStore(TEST_PARAMS);
      const s = spy();
      bindPredictor(store, s.p, () => 0);
      store.applyEnvelope(snapshotEnvelope(100, [], { self: create(SelfStateSchema, { entityId: SELF_ID, lifeState: LifeState.ALIVE, basicAttackSkillId: BASIC, position: { xMm: 0, yMm: 0 } }) }), 0);
      return { store, s };
    };
    const cast = (skillId: string) => ev({ event: { case: "castStarted", value: create(CastStartedSchema, { rootEventId: 7n, casterEntityId: SELF_ID, skillId, windupMs: 100 }) } });
    const sync = (reasons: MoveLockReason[]) => ev({ event: { case: "moveLockSync", value: create(MoveLockSyncSchema, { reasons }) } });

    it("自己的普攻、只有 CASTING 锁：不锁预测", () => {
      const { store, s } = setup();
      store.applyEnvelope(updateEnvelope(101, { events: [cast(BASIC), sync([MoveLockReason.CASTING])] }), 10);
      expect(s.locked()).toBe(false);
    });

    it("技能施法的 CASTING 锁：照旧锁住", () => {
      const { store, s } = setup();
      store.applyEnvelope(updateEnvelope(101, { events: [cast("qmj_s1"), sync([MoveLockReason.CASTING])] }), 10);
      expect(s.locked()).toBe(true);
    });

    it("普攻期间同时有控制锁：照旧锁住", () => {
      const { store, s } = setup();
      store.applyEnvelope(updateEnvelope(101, { events: [cast(BASIC), sync([MoveLockReason.CASTING, MoveLockReason.HARD_CONTROL])] }), 10);
      expect(s.locked()).toBe(true);
    });

    it("CASTING 锁但没有施法记录（施法开始还没到）：照旧锁住", () => {
      const { store, s } = setup();
      store.applyEnvelope(updateEnvelope(101, { events: [sync([MoveLockReason.CASTING])] }), 10);
      expect(s.locked()).toBe(true);
    });
  });
});
