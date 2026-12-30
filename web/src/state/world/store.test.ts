import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import {
  CooldownSyncSchema,
  EntityDiedSchema,
  LifeState,
  ResourceSyncSchema,
  AttributesSyncSchema,
  DamageDealtSchema,
  HealDoneSchema,
  SkillDamageSyncSchema,
  SelfCombatStateSchema,
  EffectAppliedSchema,
  EffectStateSchema,
  ShieldChangedSchema,
} from "../../gen/shj/v1/world_combat_pb";
import {
  CorrectionReason,
  EntityAppearanceSchema,
  EntityFlag,
  EntityFlagsChangedSchema,
  EntityLeftSchema,
  LeaveReason,
  MoveState,
  PositionCorrectionSchema,
  RespawnResultSchema,
  SnapshotReason,
  WorldEventSchema,
} from "../../gen/shj/v1/world_pb";
import { EnvelopeSchema } from "../../gen/shj/v1/common_pb";
import {
  ChannelCompletedSchema,
  ChannelInterruptedSchema,
  ChannelInterruptReason,
  ChannelKind,
  ChannelStartedSchema,
} from "../../gen/shj/v1/world_progress_pb";
import { EntityKind, EntityRefSchema } from "../../gen/shj/v1/common_types_pb";
import { createWorldStore } from "./store";
import { appearance, move, SELF_ID, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

const ev = (event: MessageInitShape<typeof WorldEventSchema>) => create(WorldEventSchema, event);

describe("怪物图鉴图 art_id（EntityAppearance 字段 18）", () => {
  it("外观带 art_id 时写进实体；没有为空串", () => {
    const store = createWorldStore(TEST_PARAMS);
    const withArt = appearance(7n);
    withArt.artId = "MON_M101_DEFAULT_ART_V001";
    store.applyEnvelope(snapshotEnvelope(100, [withArt, appearance(8n)]), 0);
    expect(store.get().entities.get(7n)?.artId).toBe("MON_M101_DEFAULT_ART_V001");
    expect(store.get().entities.get(8n)?.artId).toBe("");
  });
});

describe("服务 NPC（EntityKind NPC，npc_id 为 EntityAppearance 字段 19，P2-C14）", () => {
  it("NPC 与其他实体一样进实体表，带 npc_id；其他实体的 npc_id 为空串", () => {
    const store = createWorldStore(TEST_PARAMS);
    const npc = appearance(9n, 26000, 25000);
    npc.ref = create(EntityRefSchema, { entityId: 9n, kind: EntityKind.NPC });
    npc.npcId = "npc_fx_merchant";
    npc.hp = 0n;
    npc.hpMax = 0n;
    store.applyEnvelope(snapshotEnvelope(100, [npc, appearance(8n)]), 0);
    expect(store.get().entities.get(9n)).toMatchObject({ kind: EntityKind.NPC, npcId: "npc_fx_merchant", hp: 0, hpMax: 0 });
    expect(store.get().entities.get(8n)?.npcId).toBe("");
  });
});

describe("初始快照", () => {
  it("应用后实体表与快照一致，自身状态完整", () => {
    const store = createWorldStore(TEST_PARAMS);
    expect(store.get().phase).toBe("empty");
    expect(store.applyEnvelope(snapshotEnvelope(100, [appearance(7n, 1000, 2000), appearance(8n, -500, 30)]), 0)).toBe(true);
    const s = store.get();
    expect(s.phase).toBe("ready");
    expect(s.mapId).toBe("map_qh");
    expect(s.tickHz).toBe(20);
    expect(s.serverTick).toBe(100);
    expect([...s.entities.keys()].sort()).toEqual([7n, 8n]);
    expect(s.entities.get(7n)?.position).toEqual({ xMm: 1000, yMm: 2000 });
    expect(s.entities.get(8n)?.hp).toBe(100);
    expect(s.self?.position).toEqual({ xMm: 5000, yMm: 6000 });
    expect(s.self?.hp).toBe(80);
    expect(s.self?.mpMax).toBe(50);
    expect(s.self?.cooldowns.get("skl_a")).toEqual({ readyAtUnixMs: 1_003_000, totalMs: 3000 });
    expect(s.self?.effects).toHaveLength(1);
  });

  it("订阅者在每次应用后收到通知，取消订阅后不再收到", () => {
    const store = createWorldStore(TEST_PARAMS);
    let n = 0;
    const off = store.subscribe(() => (n += 1));
    store.applyEnvelope(snapshotEnvelope(1, []), 0);
    off();
    store.applyEnvelope(snapshotEnvelope(2, []), 0);
    expect(n).toBe(1);
  });

  it("快照之前到达的增量被忽略", () => {
    const store = createWorldStore(TEST_PARAMS);
    expect(store.applyEnvelope(updateEnvelope(5, { entered: [appearance(7n)] }), 0)).toBe(false);
    expect(store.get().entities.size).toBe(0);
  });
});

describe("增量批量", () => {
  it("进入、离开、移动后实体表正确", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n), appearance(8n)]), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        entered: [appearance(9n, 300, 400)],
        left: [create(EntityLeftSchema, { entityId: 8n, reason: LeaveReason.OUT_OF_RANGE })],
        moves: [move(7n, 1500, 0, MoveState.WALKING, 4000, 45000), move(404n, 1, 1)],
      }),
      50,
    );
    const s = store.get();
    expect([...s.entities.keys()].sort()).toEqual([7n, 9n]);
    expect(s.entities.get(7n)).toMatchObject({
      position: { xMm: 1500, yMm: 0 },
      facingMdeg: 45000,
      moveState: MoveState.WALKING,
      speedMmS: 4000,
    });
    expect(s.entities.get(9n)?.position).toEqual({ xMm: 300, yMm: 400 });
    expect(s.serverTick).toBe(101);
    expect(s.movesTruncated).toBe(false);
  });

  it("moves_truncated 被记录；旧 tick 或重复 tick 的增量被忽略", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    store.applyEnvelope(updateEnvelope(101, { movesTruncated: true, moves: [move(7n, 10, 0)] }), 50);
    expect(store.get().movesTruncated).toBe(true);
    expect(store.applyEnvelope(updateEnvelope(101, { moves: [move(7n, 999, 0)] }), 60)).toBe(false);
    expect(store.applyEnvelope(updateEnvelope(99, { moves: [move(7n, 999, 0)] }), 60)).toBe(false);
    expect(store.get().entities.get(7n)?.position.xMm).toBe(10);
  });

  it("非命中的生命变化（回满、治疗、复活，后端 b697a2b）：别的实体整体替换生命、上限、护盾；不带灵力的同步不把灵力写成 0", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [
          ev({ event: { case: "damageDealt", value: create(DamageDealtSchema, { targetEntityId: 7n, targetHpAfter: 40n, targetShieldAfter: 5n }) } }),
          // 怪回位回满：mp 为 0、resources 为空，只看生命、上限、护盾。
          ev({ event: { case: "resourceSync", value: create(ResourceSyncSchema, { entityId: 7n, hp: 192n, hpMax: 192n, shieldTotal: 0n }) } }),
          // 本人复活回满：同样不带灵力，本人灵力保持快照里的 40/50。
          ev({ event: { case: "resourceSync", value: create(ResourceSyncSchema, { entityId: SELF_ID, hp: 100n, hpMax: 100n }) } }),
        ],
      }),
      50,
    );
    const s = store.get();
    expect(s.entities.get(7n)).toMatchObject({ hp: 192, hpMax: 192, shieldTotal: 0 });
    expect(s.self).toMatchObject({ hp: 100, hpMax: 100, mp: 40, mpMax: 50 });
  });

  it("本人先收私有同步（带灵力），再收发给可见者的血条同步（灵力为 0）：灵力保持私有同步的值，生命与护盾取血条同步", () => {
    // 总指挥 2026-12-30：后端机器人把血条同步整条照抄，本人灵力被清零；网页客户端只在 mp_max>0 时更新灵力。
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [
          ev({ event: { case: "resourceSync", value: create(ResourceSyncSchema, { entityId: SELF_ID, hp: 80n, hpMax: 100n, mp: 33n, mpMax: 90n }) } }),
          ev({ event: { case: "resourceSync", value: create(ResourceSyncSchema, { entityId: SELF_ID, hp: 75n, hpMax: 100n, mp: 0n, mpMax: 0n, shieldTotal: 6n }) } }),
        ],
      }),
      50,
    );
    expect(store.get().self).toMatchObject({ hp: 75, hpMax: 100, shieldTotal: 6, mp: 33, mpMax: 90 });
  });

  it("状态位（EntityFlagsChanged 给变化后的全集）：进出安全区更新本人与别的实体；怪物回位中开始与结束", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    expect(store.get().entities.get(7n)).toMatchObject({ inSafeZone: false, returning: false });
    const flags = (entityId: bigint, ...f: EntityFlag[]) => ev({ event: { case: "entityFlagsChanged", value: create(EntityFlagsChangedSchema, { entityId, flags: f }) } });
    store.applyEnvelope(updateEnvelope(101, { events: [flags(SELF_ID, EntityFlag.IN_SAFE_ZONE), flags(7n, EntityFlag.RETURNING)] }), 50);
    expect(store.get().self?.inSafeZone).toBe(true);
    expect(store.get().entities.get(7n)).toMatchObject({ inSafeZone: false, returning: true });
    store.applyEnvelope(updateEnvelope(102, { serverTimeUnixMs: 1_002_000n, events: [flags(SELF_ID), flags(7n)] }), 100);
    expect(store.get().self?.inSafeZone).toBe(false);
    expect(store.get().entities.get(7n)?.returning).toBe(false);
  });

  it("回城读条（P2-C10）：开始、被打断带冷却、完成；别人的读条不动自己", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    expect(store.get().self).toMatchObject({ channel: null, lastChannelEnd: null, recallReadyAtUnixMs: 0 });
    const started = create(ChannelStartedSchema, { entityId: SELF_ID, kind: ChannelKind.RECALL, channelId: 3n, startedAtUnixMs: 1_000_000n, endsAtUnixMs: 1_010_000n });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "channelStarted", value: started } })] }), 50);
    expect(store.get().self?.channel?.channelId).toBe(3n);
    expect(store.get().self?.lastChannelEnd).toBeNull();
    const other = create(ChannelStartedSchema, { entityId: 7n, kind: ChannelKind.RECALL, channelId: 4n });
    const interrupted = create(ChannelInterruptedSchema, { entityId: SELF_ID, channelId: 3n, kind: ChannelKind.RECALL, reason: ChannelInterruptReason.MOVE, cooldownReadyAtUnixMs: 1_032_000n });
    store.applyEnvelope(updateEnvelope(102, { serverTimeUnixMs: 1_002_000n, events: [ev({ event: { case: "channelStarted", value: other } }), ev({ event: { case: "channelInterrupted", value: interrupted } })] }), 100);
    expect(store.get().self).toMatchObject({
      channel: null,
      recallReadyAtUnixMs: 1_032_000,
      lastChannelEnd: { outcome: "interrupted", kind: ChannelKind.RECALL, reason: ChannelInterruptReason.MOVE, cooldownReadyAtUnixMs: 1_032_000, atUnixMs: 1_002_000 },
    });
    store.applyEnvelope(updateEnvelope(103, { events: [ev({ event: { case: "channelStarted", value: { ...started, channelId: 5n } } })] }), 150);
    const done = create(ChannelCompletedSchema, { entityId: SELF_ID, channelId: 5n, kind: ChannelKind.RECALL, cooldownReadyAtUnixMs: 0n });
    store.applyEnvelope(updateEnvelope(104, { events: [ev({ event: { case: "channelCompleted", value: done } })] }), 200);
    expect(store.get().self).toMatchObject({ channel: null, recallReadyAtUnixMs: 1_032_000, lastChannelEnd: { outcome: "completed", kind: ChannelKind.RECALL } });
  });

  it("重连快照里的读条与回城冷却（P2-C10）：据此恢复读条条", () => {
    const env = snapshotEnvelope(100, []);
    const snap = env.payload.case === "worldSnapshot" ? env.payload.value : null;
    if (!snap?.self) throw new Error("fixture");
    snap.self.recallReadyAtUnixMs = 1_020_000n;
    snap.self.channel = create(ChannelStartedSchema, { entityId: SELF_ID, kind: ChannelKind.RECALL, channelId: 9n, startedAtUnixMs: 999_000n, endsAtUnixMs: 1_009_000n });
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(env, 0);
    expect(store.get().self?.channel?.channelId).toBe(9n);
    expect(store.get().self?.recallReadyAtUnixMs).toBe(1_020_000);
  });

  it("进入视野时的外观状态位：回位中取 flags", () => {
    const a = create(EntityAppearanceSchema, { ...appearance(8n), flags: [EntityFlag.RETURNING] });
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [a]), 0);
    expect(store.get().entities.get(8n)?.returning).toBe(true);
  });

  it("治疗结算（HealDone，P2-S01）：目标生命取服务端给的治疗后生命，本人与别的实体都一样", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [
          ev({ event: { case: "damageDealt", value: create(DamageDealtSchema, { targetEntityId: 7n, targetHpAfter: 40n }) } }),
          ev({ event: { case: "healDone", value: create(HealDoneSchema, { targetEntityId: 7n, amount: 25n, targetHpAfter: 65n }) } }),
          ev({ event: { case: "healDone", value: create(HealDoneSchema, { targetEntityId: SELF_ID, amount: 10n, targetHpAfter: 90n }) } }),
        ],
      }),
      50,
    );
    expect(store.get().entities.get(7n)?.hp).toBe(65);
    expect(store.get().self?.hp).toBe(90);
  });

  // P2-C12 护盾条：护盾吸收与增减只走 ShieldChanged（P2-S07g 下发节流，护盾吸收不再单独发 EffectApplied），
  // 宿主护盾总量与该护盾效果的剩余量都取服务端给的值。
  it("护盾变化（ShieldChanged）：宿主护盾总量与该护盾效果的剩余量取服务端值，本人与别的实体都一样", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    const shield = create(EffectStateSchema, { instanceId: 31n, targetEntityId: SELF_ID, statusId: "st_shield", shieldRemaining: 50n });
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [
          ev({ event: { case: "effectApplied", value: create(EffectAppliedSchema, { effect: shield }) } }),
          ev({ event: { case: "shieldChanged", value: create(ShieldChangedSchema, { entityId: SELF_ID, effectInstanceId: 31n, delta: -20n, shieldRemaining: 30n, shieldTotal: 30n }) } }),
          ev({ event: { case: "shieldChanged", value: create(ShieldChangedSchema, { entityId: 7n, effectInstanceId: 40n, delta: 12n, shieldRemaining: 12n, shieldTotal: 12n }) } }),
        ],
      }),
      50,
    );
    expect(store.get().self?.shieldTotal).toBe(30);
    expect(store.get().self?.effects.find((e) => e.instanceId === 31n)?.shieldRemaining).toBe(30n);
    expect(store.get().entities.get(7n)?.shieldTotal).toBe(12);
  });

  it("事件：伤害后生命、死亡、资源与冷却同步、属性按面板版本取新", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [
          ev({ event: { case: "damageDealt", value: create(DamageDealtSchema, { targetEntityId: 7n, targetHpAfter: 40n, targetShieldAfter: 5n }) } }),
          ev({ event: { case: "resourceSync", value: create(ResourceSyncSchema, { entityId: SELF_ID, hp: 70n, hpMax: 100n, mp: 30n, mpMax: 50n }) } }),
          ev({ event: { case: "cooldownSync", value: create(CooldownSyncSchema, { cooldowns: [{ skillId: "skl_b", readyAtUnixMs: 1_009_000n, totalMs: 9000 }] }) } }),
          ev({ event: { case: "attributesSync", value: create(AttributesSyncSchema, { panelVersion: 3n, stats: [{ statId: "ATTACK", value: 12n }] }) } }),
        ],
      }),
      50,
    );
    let s = store.get();
    expect(s.entities.get(7n)).toMatchObject({ hp: 40, shieldTotal: 5 });
    expect(s.self).toMatchObject({ hp: 70, mp: 30 });
    expect(s.self?.cooldowns.get("skl_b")?.readyAtUnixMs).toBe(1_009_000);
    expect(s.self?.cooldowns.get("skl_a")).toBeDefined();
    expect(s.self?.stats.get("ATTACK")).toBe(12);
    store.applyEnvelope(
      updateEnvelope(102, {
        events: [
          ev({ event: { case: "attributesSync", value: create(AttributesSyncSchema, { panelVersion: 2n, stats: [{ statId: "ATTACK", value: 1n }] }) } }),
          ev({ event: { case: "entityDied", value: create(EntityDiedSchema, { entityId: 7n, lifeState: LifeState.DEATH_COMMITTED }) } }),
        ],
      }),
      100,
    );
    s = store.get();
    expect(s.self?.stats.get("ATTACK")).toBe(12);
    expect(s.entities.get(7n)?.lifeState).toBe(LifeState.DEATH_COMMITTED);
  });

  // 技能提示的预计伤害（S07c）：SkillDamageSync 按 skill_id 整体替换伤害上下限，比已有面板版本旧的丢弃。
  it("预计伤害同步：按技能替换上下限，其他字段不变；旧版本丢弃；不认识的技能忽略", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    const sync = (version: bigint, min: bigint, max: bigint, skillId = "skl_a") =>
      ev({ event: { case: "skillDamageSync", value: create(SkillDamageSyncSchema, { panelVersion: version, ranges: [{ skillId, damageMin: min, damageMax: max }] }) } });
    store.applyEnvelope(updateEnvelope(101, { events: [sync(3n, 30n, 40n), sync(3n, 1n, 2n, "skl_unknown")] }), 50);
    let a = store.get().self?.skills.get("skl_a");
    expect([a?.damageMin, a?.damageMax, a?.nameKey]).toEqual([30n, 40n, "loc.skill.qmj_a0.name"]);
    expect(store.get().self?.skills.has("skl_unknown")).toBe(false);
    store.applyEnvelope(updateEnvelope(102, { serverTimeUnixMs: 1_002_000n, events: [ev({ event: { case: "attributesSync", value: create(AttributesSyncSchema, { panelVersion: 5n }) } }), sync(4n, 1n, 2n)] }), 100);
    a = store.get().self?.skills.get("skl_a");
    expect([a?.damageMin, a?.damageMax]).toEqual([30n, 40n]);
  });

  it("位置纠正更新自身权威位置并记录原因", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    store.applyEnvelope(
      updateEnvelope(101, {
        correction: create(PositionCorrectionSchema, {
          position: { xMm: 7, yMm: 8 },
          facing: { angleMdeg: 1000 },
          reason: CorrectionReason.BLOCKED,
          lastAcceptedSeq: 12,
        }),
      }),
      50,
    );
    const self = store.get().self;
    expect(self?.position).toEqual({ xMm: 7, yMm: 8 });
    expect(self?.lastCorrection).toMatchObject({ reason: CorrectionReason.BLOCKED, lastAcceptedSeq: 12, tick: 101 });
  });
});

describe("重连", () => {
  it("新快照整表替换，不残留旧实体，也不残留旧插值历史", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n), appearance(8n)]), 0);
    store.applyEnvelope(updateEnvelope(101, { moves: [move(7n, 100, 0)] }), 50);
    store.applyEnvelope(snapshotEnvelope(500, [appearance(8n, 9, 9), appearance(10n)], { reason: SnapshotReason.RESUME }), 5000);
    const s = store.get();
    expect([...s.entities.keys()].sort((a, b) => Number(a - b))).toEqual([8n, 10n]);
    expect(s.entities.get(8n)?.position).toEqual({ xMm: 9, yMm: 9 });
    expect(s.snapshotReason).toBe(SnapshotReason.RESUME);
    expect(s.serverTick).toBe(500);
    expect(store.sampleEntity(7n, 5000)).toBeNull();
  });

  it("重连快照的 tick 小于旧 tick（服务端重启）也照样接受", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(900, [appearance(7n)]), 0);
    expect(store.applyEnvelope(snapshotEnvelope(10, [appearance(8n)]), 100)).toBe(true);
    expect([...store.get().entities.keys()]).toEqual([8n]);
    expect(store.get().serverTick).toBe(10);
  });
});

describe("插值", () => {
  function setup() {
    const store = createWorldStore(TEST_PARAMS);
    // 快照 tick 100 在本地 1000ms 到达；tick 间隔 50ms。
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n, 0, 0)]), 1000);
    store.applyEnvelope(updateEnvelope(101, { moves: [move(7n, 1000, 0, MoveState.WALKING, 20000)] }), 1050);
    store.applyEnvelope(updateEnvelope(102, { moves: [move(7n, 2000, 0, MoveState.WALKING, 20000)] }), 1100);
    return store;
  }

  it("渲染延后两个 tick：中间时刻是两帧之间的线性插值", () => {
    const store = setup();
    // 本地 1125 ≈ tick 102.5，渲染 tick 100.5，位于 tick100(0) 与 tick101(1000) 中点。
    expect(store.sampleEntity(7n, 1125)?.position).toEqual({ xMm: 500, yMm: 0 });
    expect(store.sampleEntity(7n, 1125)?.extrapolated).toBe(false);
    // 渲染 tick 101.25：1000 + 250
    expect(store.sampleEntity(7n, 1125 + 37.5)?.position.xMm).toBe(1250);
  });

  it("插值不改实体表里的权威值", () => {
    const store = setup();
    store.sampleEntity(7n, 1125);
    expect(store.get().entities.get(7n)?.position).toEqual({ xMm: 2000, yMm: 0 });
  });

  it("缺帧时按移速短时外推，并有上限", () => {
    const store = setup();
    // 渲染 tick 103（超出最新帧 1 tick = 50ms）：2000 + 20000*0.05
    const near = store.sampleEntity(7n, 1100 + 150);
    expect(near?.position.xMm).toBe(3000);
    expect(near?.extrapolated).toBe(true);
    // 很久没有新帧：最多外推 250ms = 5000mm
    expect(store.sampleEntity(7n, 1100 + 5000)?.position.xMm).toBe(7000);
  });

  it("离开的实体取不到位置；未知实体取不到位置", () => {
    const store = setup();
    store.applyEnvelope(updateEnvelope(103, { left: [create(EntityLeftSchema, { entityId: 7n })] }), 1150);
    expect(store.sampleEntity(7n, 1200)).toBeNull();
    expect(store.sampleEntity(99n, 1200)).toBeNull();
  });

  it("sampleAll 覆盖全部可见实体", () => {
    const store = setup();
    store.applyEnvelope(updateEnvelope(103, { entered: [appearance(8n, 5, 5)] }), 1150);
    expect([...store.sampleAll(1200).keys()].sort()).toEqual([7n, 8n]);
  });
});

describe("复活结果", () => {
  it("RespawnResult 更新自身权威位置与生命", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    const result = create(RespawnResultSchema, {
      position: { xMm: 1, yMm: 2 },
      hp: 90n,
      hpMax: 100n,
      mp: 10n,
      mpMax: 50n,
      lifeState: LifeState.ALIVE,
    });
    const env = create(EnvelopeSchema, { serverTick: 101n, payload: { case: "respawnResult", value: result } });
    expect(store.applyEnvelope(env, 10)).toBe(true);
    expect(store.get().self).toMatchObject({ position: { xMm: 1, yMm: 2 }, hp: 90, mp: 10 });
  });
});

describe("服务端时间", () => {
  it("serverUnixMs 由快照的服务端时间与 tick 推进估计", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 1000);
    expect(store.serverUnixMs(1000)).toBe(1_000_000);
    expect(store.serverUnixMs(1500)).toBe(1_000_500);
  });

  it("增量帧带 server_time_unix_ms 时按它校正（P1-S07）：实际 tick 慢于名义频率也不跑到服务端前面", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 1000);
    // 名义频率下 tick 110 应在 1500 本地毫秒到达；实际服务端在 Unix 1_000_500 时只走到 tick 104。
    store.applyEnvelope(updateEnvelope(104, { serverTimeUnixMs: 1_000_500n }), 1500);
    expect(Math.abs(store.serverUnixMs(1500) - 1_000_500)).toBeLessThanOrEqual(1);
  });
});

describe("快照前到达的增量", () => {
  const entered = (store: ReturnType<typeof createWorldStore>) => [...store.get().entities.keys()].sort();

  it("更新先于快照到达：快照后看得到更新里进入的实体", () => {
    const store = createWorldStore(TEST_PARAMS);
    expect(store.applyEnvelope(updateEnvelope(101, { entered: [appearance(9n, 300, 400)] }), 0)).toBe(false);
    expect(store.pendingUpdates().buffered).toBe(1);
    expect(store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 10)).toBe(true);
    expect(entered(store)).toEqual([7n, 9n]);
    expect(store.get().serverTick).toBe(101);
    expect(store.get().entities.get(9n)?.position).toEqual({ xMm: 300, yMm: 400 });
    expect(store.pendingUpdates().buffered).toBe(0);
  });

  it("tick 不大于快照 tick 的被丢弃，其余按 tick 顺序应用（乱序到达）", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(updateEnvelope(103, { moves: [move(9n, 3000, 0)] }), 0);
    store.applyEnvelope(updateEnvelope(99, { entered: [appearance(5n)] }), 0);
    store.applyEnvelope(updateEnvelope(100, { entered: [appearance(6n)] }), 0);
    store.applyEnvelope(updateEnvelope(101, { entered: [appearance(9n, 100, 0)] }), 0);
    store.applyEnvelope(updateEnvelope(102, { moves: [move(9n, 2000, 0)] }), 0);
    store.applyEnvelope(snapshotEnvelope(100, []), 10);
    expect(entered(store)).toEqual([9n]);
    expect(store.get().entities.get(9n)?.position).toEqual({ xMm: 3000, yMm: 0 });
    expect(store.get().serverTick).toBe(103);
  });

  it("缓存超上限时丢 tick 最小的并计数", () => {
    const store = createWorldStore(TEST_PARAMS);
    for (const t of [106, 101, 105, 102, 104, 103]) {
      store.applyEnvelope(updateEnvelope(t, { entered: [appearance(BigInt(t))] }), 0);
    }
    expect(store.pendingUpdates()).toEqual({ buffered: 4, dropped: 2 });
    store.applyEnvelope(snapshotEnvelope(100, []), 10);
    expect(entered(store)).toEqual([103n, 104n, 105n, 106n]);
    expect(store.pendingUpdates()).toEqual({ buffered: 0, dropped: 2 });
  });

  it("同 tick 重复到达只缓存一份", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(updateEnvelope(101, { entered: [appearance(9n)] }), 0);
    store.applyEnvelope(updateEnvelope(101, { entered: [appearance(9n)] }), 0);
    expect(store.pendingUpdates().buffered).toBe(1);
  });

  it("clearPending 清空缓存与计数，之后的快照不再应用旧增量", () => {
    const store = createWorldStore(TEST_PARAMS);
    for (const t of [101, 102, 103, 104, 105]) store.applyEnvelope(updateEnvelope(t, { entered: [appearance(BigInt(t))] }), 0);
    store.clearPending();
    expect(store.pendingUpdates()).toEqual({ buffered: 0, dropped: 0 });
    store.applyEnvelope(snapshotEnvelope(100, []), 10);
    expect(entered(store)).toEqual([]);
  });
});

// P2-S07f：战斗状态与脱战时刻。快照给初值，私有事件 self_combat_state 更新；脱战时 in_combat=false、时刻 0。
describe("战斗状态（P2-S07f）", () => {
  it("快照与事件更新战斗状态和脱战时刻", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(store.get().self).toMatchObject({ inCombat: false, leavesCombatAtUnixMs: 0 });
    const combat = (inCombat: boolean, at: number) => ({ event: { case: "selfCombatState" as const, value: create(SelfCombatStateSchema, { inCombat, leavesCombatAtUnixMs: BigInt(at) }) } });
    store.applyEnvelope(updateEnvelope(101, { events: [combat(true, 1_008_000)] }), 50);
    expect(store.get().self).toMatchObject({ inCombat: true, leavesCombatAtUnixMs: 1_008_000 });
    store.applyEnvelope(updateEnvelope(102, { events: [combat(false, 0)] }), 100);
    expect(store.get().self).toMatchObject({ inCombat: false, leavesCombatAtUnixMs: 0 });
  });
});
