import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { CastStartedSchema, LifeState } from "../gen/shj/v1/world_combat_pb";
import { SelfStateSchema, WorldEventSchema } from "../gen/shj/v1/world_pb";
import { CooldownSyncSchema } from "../gen/shj/v1/world_combat_pb";
import { createWorldStore } from "../state/world";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "../state/world/testing/fixtures";
import { readSkillBar, type SkillBarInput } from "./hud-skills";
import { skillDisplayOf } from "./skill-display";

interface SelfOver {
  readonly mp?: bigint;
  readonly casting?: boolean;
  readonly life?: LifeState;
  readonly cooldowns?: readonly { skillId: string; readyAtUnixMs: bigint; totalMs: number }[];
}

function build(over: SelfOver = {}, monsters = [appearance(7n, 6500, 6000)]) {
  const store = createWorldStore(TEST_PARAMS);
  store.applyEnvelope(
    snapshotEnvelope(100, monsters, {
      self: create(SelfStateSchema, {
        entityId: 1n,
        characterId: "c-1",
        name: "me",
        position: { xMm: 5000, yMm: 6000 },
        facing: { angleMdeg: 0 },
        lifeState: over.life ?? LifeState.ALIVE,
        hp: 80n,
        hpMax: 100n,
        mp: over.mp ?? 40n,
        mpMax: 50n,
        basicAttackSkillId: "qmj_a0",
        equippedSkillIds: ["qmj_a1", "qmj_a2", "qmj_s2", ""],
        unlockedSkillIds: ["qmj_a0", "qmj_a1", "qmj_s2"],
        cooldowns: over.cooldowns ? [...over.cooldowns] : [{ skillId: "qmj_a1", readyAtUnixMs: 1_003_000n, totalMs: 5000 }],
        casting: over.casting ? create(CastStartedSchema, { rootEventId: 1n, casterEntityId: 1n, skillId: "qmj_a3", castSeq: 1 }) : undefined,
      }),
    }),
    0,
  );
  return store;
}

const INPUT: SkillBarInput = { selected: null, self: { x: 5, y: 6 }, serverUnixMs: 1_001_000, ui: { pendingSkillId: null, failure: null } };

describe("技能区展示数据（世界侧）", () => {
  it("四个键：普攻在前，再按装配顺序取门派主动，空槽不显示", () => {
    const bar = readSkillBar(build().get(), INPUT);
    expect(bar.skills.map((s) => [s.slot, s.skillId])).toEqual([
      ["basic", "qmj_a0"],
      ["s1", "qmj_a1"],
      ["s2", "qmj_a2"],
      ["s3", "qmj_s2"],
    ]);
  });

  it("技能名走文案表", () => {
    const [basic, a1] = readSkillBar(build().get(), INPUT).skills;
    expect(basic?.name).toBe("御剑普攻");
    expect(a1?.name).toBe("破军斩");
  });

  it("冷却剩余 = 服务端到期时刻 − 服务端时钟估计，按 100 毫秒向上取整；到期后为 0", () => {
    const state = build().get();
    const left = (ms: number) => readSkillBar(state, { ...INPUT, serverUnixMs: ms }).skills[1];
    expect(left(1_001_000)?.cooldownLeftMs).toBe(2000);
    expect(left(1_001_000)?.cooldownTotalMs).toBe(5000);
    expect(left(1_002_951)?.cooldownLeftMs).toBe(100);
    expect(left(1_003_000)?.cooldownLeftMs).toBe(0);
    expect(left(1_009_000)?.cooldownLeftMs).toBe(0);
  });

  it("服务端时钟未知时不显示冷却，不用本地时间猜", () => {
    expect(readSkillBar(build().get(), { ...INPUT, serverUnixMs: null }).skills[1]?.cooldownLeftMs).toBe(0);
  });

  it("重连后新快照整体替换冷却：显示与新快照里的到期时刻一致", () => {
    const store = build();
    const before = readSkillBar(store.get(), INPUT).skills[1];
    expect(before?.cooldownLeftMs).toBe(2000);
    store.applyEnvelope(
      snapshotEnvelope(300, [], {
        self: create(SelfStateSchema, {
          entityId: 1n,
          position: { xMm: 5000, yMm: 6000 },
          lifeState: LifeState.ALIVE,
          mp: 40n,
          mpMax: 50n,
          basicAttackSkillId: "qmj_a0",
          equippedSkillIds: ["qmj_a1"],
          unlockedSkillIds: ["qmj_a0", "qmj_a1"],
          cooldowns: [{ skillId: "qmj_a1", readyAtUnixMs: 1_001_500n, totalMs: 5000 }],
        }),
      }),
      50,
    );
    expect(readSkillBar(store.get(), INPUT).skills[1]?.cooldownLeftMs).toBe(500);
  });

  it("增量冷却同步（CooldownSync）后按新到期时刻显示", () => {
    const store = build();
    store.applyEnvelope(
      updateEnvelope(101, {
        events: [create(WorldEventSchema, { event: { case: "cooldownSync", value: create(CooldownSyncSchema, { cooldowns: [{ skillId: "qmj_a1", readyAtUnixMs: 1_004_000n, totalMs: 5000 }] }) } })],
      }),
      10,
    );
    expect(readSkillBar(store.get(), INPUT).skills[1]?.cooldownLeftMs).toBe(3000);
  });

  it("未解锁的技能标记 unlocked=false；普攻总是解锁", () => {
    const skills = readSkillBar(build().get(), INPUT).skills;
    expect(skills.map((s) => s.unlocked)).toEqual([true, true, false, true]);
  });

  it("资源不足：灵力低于技能耗费时标记（耗费来自下发的技能数据，不在这里写）", () => {
    const cost = skillDisplayOf("qmj_s2").cost;
    const skills = readSkillBar(build({ mp: BigInt(cost - 1) }).get(), INPUT).skills;
    // mp = 耗费 − 1：耗费更大的 a2、s2 不足，耗费更小的普攻与 a1 够用。
    expect(skills.map((s) => s.resourceShort)).toEqual([false, false, true, true]);
    expect(readSkillBar(build({ mp: 50n }).get(), INPUT).skills.some((s) => s.resourceShort)).toBe(false);
  });

  it("单体技能没选目标：noTarget；选中且在距离内：正常；超出距离：outOfRange", () => {
    const state = build({}, [appearance(7n, 6500, 6000), appearance(8n, 14000, 6000)]).get();
    const none = readSkillBar(state, INPUT).skills;
    expect(none[0]?.noTarget).toBe(true);
    expect(none[1]?.noTarget).toBe(false);
    const near = readSkillBar(state, { ...INPUT, selected: 7n }).skills;
    expect(near[0]).toMatchObject({ noTarget: false, outOfRange: false });
    const far = readSkillBar(state, { ...INPUT, selected: 8n }).skills;
    expect(far[0]?.outOfRange).toBe(true);
    expect(far[3]?.outOfRange).toBe(true);
    expect(far[1]?.outOfRange).toBe(false);
  });

  it("施法中（前摇或后摇）标记 casting，已倒下时没有目标可言", () => {
    expect(readSkillBar(build({ casting: true }).get(), INPUT).casting).toBe(true);
    expect(readSkillBar(build().get(), INPUT).casting).toBe(false);
  });

  it("等待与失败原因原样带上", () => {
    const failure = { skillId: "qmj_a1", text: "技能冷却中。", n: 2 };
    const bar = readSkillBar(build().get(), { ...INPUT, ui: { pendingSkillId: "qmj_a1", failure } });
    expect(bar.pendingSkillId).toBe("qmj_a1");
    expect(bar.failure).toEqual(failure);
  });

  it("没有自身状态时技能区为空", () => {
    expect(readSkillBar(createWorldStore(TEST_PARAMS).get(), INPUT).skills).toEqual([]);
  });
});
