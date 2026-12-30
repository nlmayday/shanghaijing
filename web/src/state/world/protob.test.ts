// DEC-2026-128 协议任务 b 的下发字段进状态层：技能显示数据、移动锁定、怪物层级、复活点名称、纠正所在 tick。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EntityDiedSchema, GroundWarningSchema, LifeState, SkillDisplaySchema } from "../../gen/shj/v1/world_combat_pb";
import { EnvelopeSchema } from "../../gen/shj/v1/common_pb";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import {
  MonsterRank,
  MoveLockReason,
  MoveLockSyncSchema,
  PositionCorrectionSchema,
  RespawnResultSchema,
  ManualDisplaySchema,
  ManualSwitchStateSchema,
  SelfSkillsChangedSchema,
  SelfStateSchema,
  WorldEventSchema,
} from "../../gen/shj/v1/world_pb";
import { CultivationChangedSchema, QuestKind, QuestState, QuestTrackerUpdateSchema, RealmNodeChangedSchema, TutorialMode, TutorialStepUpdateSchema } from "../../gen/shj/v1/world_progress_pb";
import { createWorldStore } from "./index";
import { appearance, SELF_ID, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

const ev = (event: MessageInitShape<typeof WorldEventSchema>) => create(WorldEventSchema, event);

function withSelf(init: MessageInitShape<typeof SelfStateSchema>, visible = [appearance(7n)]) {
  const store = createWorldStore(TEST_PARAMS);
  store.applyEnvelope(
    snapshotEnvelope(100, visible, { self: create(SelfStateSchema, { entityId: SELF_ID, lifeState: LifeState.ALIVE, ...init }) }),
    0,
  );
  return store;
}

describe("协议任务 b 字段进状态层", () => {
  it("快照的技能显示数据按技能 ID 存进自身状态", () => {
    const store = withSelf({ skills: [create(SkillDisplaySchema, { skillId: "qmj_a0", rangeMm: 9100 })] });
    expect(store.get().self?.skills.get("qmj_a0")?.rangeMm).toBe(9100);
  });

  it("SelfSkillsChanged 整体替换技能显示数据、技能栏、普攻、已解锁与功法（DEC-2026-131）", () => {
    const store = withSelf({
      manualId: "m_old",
      basicAttackSkillId: "qmj_a1",
      equippedSkillIds: ["qmj_s1"],
      unlockedSkillIds: ["qmj_s1"],
      skills: [create(SkillDisplaySchema, { skillId: "qmj_s1", rangeMm: 3000 }), create(SkillDisplaySchema, { skillId: "qmj_a1", rangeMm: 2000 })],
    });
    const changed = create(SelfSkillsChangedSchema, {
      manualId: "m_new",
      basicAttackSkillId: "qmj_a2",
      equippedSkillIds: ["qmj_s2", "qmj_s3"],
      unlockedSkillIds: ["qmj_s2", "qmj_s3"],
      skills: [create(SkillDisplaySchema, { skillId: "qmj_s2", rangeMm: 0 }), create(SkillDisplaySchema, { skillId: "qmj_s3", rangeMm: 7000 })],
    });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "selfSkillsChanged", value: changed } })] }), 10);
    const self = store.get().self;
    expect(self?.manualId).toBe("m_new");
    expect(self?.basicAttackSkillId).toBe("qmj_a2");
    expect(self?.equippedSkillIds).toEqual(["qmj_s2", "qmj_s3"]);
    expect(self?.unlockedSkillIds).toEqual(["qmj_s2", "qmj_s3"]);
    expect([...(self?.skills.keys() ?? [])]).toEqual(["qmj_s2", "qmj_s3"]);
    expect(self?.skills.get("qmj_s2")?.rangeMm).toBe(0);
  });

  it("怪物层级随外观进实体表", () => {
    const monster = { ...appearance(7n), rank: MonsterRank.ELITE };
    const store = withSelf({}, [monster]);
    expect(store.get().entities.get(7n)?.rank).toBe(MonsterRank.ELITE);
  });

  it("异种词缀（P2-C24）：词缀 ID 与名称文案键随外观进实体表；没有词缀为空串", () => {
    const rare = { ...appearance(7n), affixId: "rift", affixNameKey: "loc.monster.affix.rift.name" };
    const store = withSelf({}, [rare, appearance(8n)]);
    expect(store.get().entities.get(7n)).toMatchObject({ affixId: "rift", affixNameKey: "loc.monster.affix.rift.name" });
    expect(store.get().entities.get(8n)).toMatchObject({ affixId: "", affixNameKey: "" });
  });

  it("地面预警（P2-C23）：GroundWarning 按 warning_id 记下；之后的事件到来时清掉已过生效时刻的旧预警", () => {
    const store = withSelf({});
    const gw = (warningId: bigint, starts: bigint, lands: bigint) => create(GroundWarningSchema, { warningId, shape: {}, startsAtUnixMs: starts, landsAtUnixMs: lands });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "groundWarning", value: gw(1n, 1000n, 1600n) } })] }), 10);
    expect([...store.get().groundWarnings.keys()]).toEqual([1n]);
    store.applyEnvelope(updateEnvelope(102, { serverTimeUnixMs: 5000n, events: [ev({ event: { case: "groundWarning", value: gw(2n, 5000n, 6000n) } })] }), 20);
    expect([...store.get().groundWarnings.keys()]).toEqual([2n]);
  });

  it("移动锁定：快照给初值，MoveLockSync 整体替换，空表示解除", () => {
    const store = withSelf({ moveLocks: [MoveLockReason.HARD_CONTROL] });
    expect(store.get().self?.moveLocks).toEqual([MoveLockReason.HARD_CONTROL]);
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "moveLockSync", value: create(MoveLockSyncSchema, { reasons: [] }) } })] }), 10);
    expect(store.get().self?.moveLocks).toEqual([]);
  });

  it("复活点名称：死亡事件写入、快照恢复、复活后清空", () => {
    const store = withSelf({ lifeState: LifeState.RESPAWNABLE, respawnPointNameKey: "loc.respawn.qh.name" });
    expect(store.get().self?.respawnPointNameKey).toBe("loc.respawn.qh.name");
    store.applyEnvelope(create(EnvelopeSchema, { serverTick: 101n, payload: { case: "respawnResult", value: create(RespawnResultSchema, { lifeState: LifeState.ALIVE }) } }), 10);
    expect(store.get().self?.respawnPointNameKey).toBe("");
    const died = create(EntityDiedSchema, { entityId: SELF_ID, lifeState: LifeState.DYING_LOCKED, respawnPointNameKey: "loc.respawn.b.name" });
    store.applyEnvelope(updateEnvelope(102, { events: [ev({ event: { case: "entityDied", value: died } })] }), 20);
    expect(store.get().self?.respawnPointNameKey).toBe("loc.respawn.b.name");
  });

  it("修为：快照给初值，CultivationChanged 整体替换（经验条，DEC-2026-167）", () => {
    const store = withSelf({ cultivation: { realmNode: 3, cultivation: 100n, cultivationRequired: 1000n, nodeNameKey: "loc.realm.node.3" } });
    expect(store.get().self?.cultivation).toEqual({ current: 100, required: 1000, breakthroughReady: false, nodeNameKey: "loc.realm.node.3", breakthroughEnabled: false, nextUnlockIds: [], full: false, nextNode: 0 });
    const changed = create(CultivationChangedSchema, { state: { realmNode: 3, cultivation: 1000n, cultivationRequired: 1000n, breakthroughReady: true, nodeNameKey: "loc.realm.node.3", breakthroughEnabled: true, nextUnlockIds: ["zyw_a2"], cultivationFull: true }, delta: 30n });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "cultivationChanged", value: changed } })] }), 10);
    // B09 字段 6、7：突破开关与下一节点解锁的技能，原样带到境界页；字段 8：节点内已满（服务端算好）。
    expect(store.get().self?.cultivation).toEqual({ current: 1000, required: 1000, breakthroughReady: true, nodeNameKey: "loc.realm.node.3", breakthroughEnabled: true, nextUnlockIds: ["zyw_a2"], full: true, nextNode: 0 });
  });

  // P2-B09c：突破入口关着时 breakthrough_ready 为假，但节点内已满照样由服务端 cultivation_full 告诉客户端。
  it("修为已满（cultivation_full）与突破入口无关，原样带上", () => {
    const store = withSelf({ cultivation: { realmNode: 4, cultivation: 3500n, cultivationRequired: 3500n, breakthroughReady: false, breakthroughEnabled: false, cultivationFull: true } });
    expect(store.get().self?.cultivation).toMatchObject({ breakthroughReady: false, full: true });
  });

  it("节点提升（B09 RealmNodeChanged）：自己的节点与修为整体替换，记下这次提升供提示（来去节点、解锁、名称）", () => {
    const store = withSelf({ realmNode: 3, cultivation: { realmNode: 3, cultivation: 1000n, cultivationRequired: 1000n, breakthroughReady: true } });
    expect(store.get().self?.lastNodeUp).toBeNull();
    const up = create(RealmNodeChangedSchema, { fromNode: 3, toNode: 4, unlockIds: ["unlock_bag_10"], nameKey: "loc.realm.node.4", state: { realmNode: 4, cultivation: 0n, cultivationRequired: 2000n, nodeNameKey: "loc.realm.node.4" } });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "realmNodeChanged", value: up } })] }), 10);
    const self = store.get().self;
    expect(self?.realmNode).toBe(4);
    expect(self?.cultivation).toEqual({ current: 0, required: 2000, breakthroughReady: false, nodeNameKey: "loc.realm.node.4", breakthroughEnabled: false, nextUnlockIds: [], full: false, nextNode: 0 });
    // statsBefore：提升前那一刻的属性面板（P2-C16 实跑：窗口在提升后才打开、或面板晚到时，提示没有属性变化）。
    expect(self?.lastNodeUp).toEqual({ fromNode: 3, toNode: 4, unlockIds: ["unlock_bag_10"], nameKey: "loc.realm.node.4", tick: 101, statsBefore: self?.lastNodeUp?.statsBefore });
    expect(self?.lastNodeUp?.statsBefore).toBeInstanceOf(Map);
  });

  it("任务追踪（B13）：快照给全量，QuestTrackerUpdate 按 questId 覆盖、移除，不改旧数组", () => {
    const q = (questId: string, over: Record<string, unknown> = {}) => ({ questId, state: QuestState.ACTIVE, kind: QuestKind.MAIN, titleKey: `loc.quest.${questId}.name`, tracked: true, trackOrder: 1, ...over });
    const store = withSelf({ quests: [q("q1"), q("q2", { kind: QuestKind.SIDE, trackOrder: 2 })] });
    const first = store.get().self?.quests;
    expect(first?.map((x) => x.questId)).toEqual(["q1", "q2"]);
    const update = create(QuestTrackerUpdateSchema, { upserts: [q("q2", { state: QuestState.COMPLETABLE, kind: QuestKind.SIDE, trackOrder: 2 }), q("q3", { trackOrder: 3 })], removedQuestIds: ["q1"] });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "questTrackerUpdate", value: update } })] }), 10);
    const next = store.get().self?.quests;
    expect(next?.map((x) => [x.questId, x.state])).toEqual([["q2", QuestState.COMPLETABLE], ["q3", QuestState.ACTIVE]]);
    expect(first?.map((x) => x.questId)).toEqual(["q1", "q2"]);
  });


  it("教学（P2-B15）：快照带进行中的一步；TutorialStepUpdate 整体替换；不带 step 表示流程结束，清空", () => {
    const step = (stepId: string, index: number) => ({ flowId: "tut_forced", stepId, mode: TutorialMode.FORCED, index, total: 5, titleKey: "t", hintKey: "h" });
    const store = withSelf({ tutorial: { flowId: "tut_forced", step: step("s1", 1) } });
    expect(store.get().self?.tutorial?.step?.stepId).toBe("s1");
    const next = create(TutorialStepUpdateSchema, { flowId: "tut_forced", step: step("s2", 2) });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "tutorialStepUpdate", value: next } })] }), 10);
    expect(store.get().self?.tutorial?.step?.stepId).toBe("s2");
    store.applyEnvelope(updateEnvelope(102, { events: [ev({ event: { case: "tutorialStepUpdate", value: create(TutorialStepUpdateSchema, { flowId: "tut_forced" }) } })] }), 20);
    expect(store.get().self?.tutorial).toBeNull();
  });

  it("快照没有教学时为空", () => {
    expect(withSelf({}).get().self?.tutorial).toBeNull();
  });

  it("快照没有修为时为空", () => {
    expect(withSelf({}).get().self?.cultivation).toBeNull();
  });

  it("纠正记下位置所在的权威 tick（纠正自带的 server_tick，不是收到时的帧 tick）", () => {
    const store = withSelf({});
    const correction = create(PositionCorrectionSchema, { position: { xMm: 1, yMm: 2 }, lastAcceptedSeq: 3, serverTick: 95n });
    store.applyEnvelope(updateEnvelope(101, { correction }), 10);
    expect(store.get().self?.lastCorrection?.positionTick).toBe(95);
    expect(store.get().self?.lastCorrection?.tick).toBe(101);
  });
});

describe("击杀者（死亡画面写“被谁击倒”，界面改造第四步）", () => {
  it("死亡事件记下击杀者的种类、名字与模板（之后它离开视野也还在）；复活后清空", () => {
    const store = withSelf({}, [appearance(7n)]);
    const died = create(EntityDiedSchema, { entityId: SELF_ID, killerEntityId: 7n, lifeState: LifeState.DYING_LOCKED });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "entityDied", value: died } })] }), 10);
    expect(store.get().self?.killer).toEqual({ kind: EntityKind.MONSTER, name: "e7", templateId: "mon_test" });
    store.applyEnvelope(create(EnvelopeSchema, { serverTick: 102n, payload: { case: "respawnResult", value: create(RespawnResultSchema, { lifeState: LifeState.ALIVE }) } }), 20);
    expect(store.get().self?.killer).toBeNull();
  });
  it("环境致死（击杀者为 0）或击杀者不在视野里：没有击杀者", () => {
    const store = withSelf({});
    const died = create(EntityDiedSchema, { entityId: SELF_ID, killerEntityId: 99n, lifeState: LifeState.DYING_LOCKED });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "entityDied", value: died } })] }), 10);
    expect(store.get().self?.killer).toBeNull();
  });
});

describe("已发现的地图（后端 f84e2ace，WorldSnapshot 字段 12）", () => {
  it("每次快照整个替换本地的已发现地图集合", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [], { discoveredMapIds: ["town01", "w01"], discoveredRegionIds: ["hub", "qingqiu"] }), 0);
    expect(store.get().discoveredMapIds).toEqual(["town01", "w01"]);
    store.applyEnvelope(snapshotEnvelope(200, [], { discoveredMapIds: ["w02"] }), 10);
    expect(store.get().discoveredMapIds).toEqual(["w02"]);
  });
});

// P2-A09：功法切换的冷却、下一次费用与是否免费，快照与 SelfSkillsChanged 都带（缺省视为没有，不是“免费”）。
describe("功法切换状态（ManualSwitchState）", () => {
  const sw = (over: Partial<{ readyAtUnixMs: bigint; nextCost: bigint; nextFree: boolean; currencyId: string; unlockNode: number }>) => create(ManualSwitchStateSchema, { readyAtUnixMs: 0n, nextCost: 0n, nextFree: false, currencyId: "spirit_stone", unlockNode: 3, ...over });

  it("快照带的进自身状态；金额与时刻换成数字", () => {
    const store = withSelf({ manualSwitch: sw({ readyAtUnixMs: 5000n, nextCost: 1200n }) });
    expect(store.get().self?.manualSwitch).toEqual({ readyAtUnixMs: 5000, nextCost: 1200, nextFree: false, currencyId: "spirit_stone", unlockNode: 3 });
  });

  it("快照没带时为 null", () => {
    expect(withSelf({}).get().self?.manualSwitch).toBeNull();
  });

  it("SelfSkillsChanged 带的整体替换；没带时保留原值", () => {
    const store = withSelf({ manualSwitch: sw({ nextFree: true }) });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "selfSkillsChanged", value: create(SelfSkillsChangedSchema, { manualSwitch: sw({ readyAtUnixMs: 9000n, nextCost: 800n }) }) } })] }), 10);
    expect(store.get().self?.manualSwitch).toMatchObject({ readyAtUnixMs: 9000, nextCost: 800, nextFree: false });
    store.applyEnvelope(updateEnvelope(102, { events: [ev({ event: { case: "selfSkillsChanged", value: create(SelfSkillsChangedSchema, {}) } })] }), 20);
    expect(store.get().self?.manualSwitch?.readyAtUnixMs).toBe(9000);
  });
});

// P2-A09b：本门派功法列表与主动槽开放节点，快照与 SelfSkillsChanged 都带完整值（整体替换）。
describe("功法列表与槽位开放节点（P2-A09b）", () => {
  const manual = (manualId: string) => create(ManualDisplaySchema, { manualId, nameKey: `loc.manual.${manualId}.name`, shallowSkillId: `${manualId}_1`, finisherSkillId: `${manualId}_2` });
  it("快照带的进自身状态", () => {
    const store = withSelf({ manuals: [manual("qmj_sha"), manual("qmj_qing")], slotUnlockNodes: [1, 1, 3, 5] });
    expect(store.get().self?.manuals.map((m) => m.manualId)).toEqual(["qmj_sha", "qmj_qing"]);
    expect(store.get().self?.slotUnlockNodes).toEqual([1, 1, 3, 5]);
  });
  it("SelfSkillsChanged 整体替换", () => {
    const store = withSelf({ manuals: [manual("qmj_sha")], slotUnlockNodes: [1] });
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "selfSkillsChanged", value: create(SelfSkillsChangedSchema, { manuals: [manual("qmj_qing")], slotUnlockNodes: [1, 2] }) } })] }), 10);
    expect(store.get().self?.manuals.map((m) => m.manualId)).toEqual(["qmj_qing"]);
    expect(store.get().self?.slotUnlockNodes).toEqual([1, 2]);
  });
});
