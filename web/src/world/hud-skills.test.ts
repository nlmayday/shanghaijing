import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { CastStartedSchema, GroundAreaStance, LifeState, ShapeKind, SkillAimKind, SkillDisplaySchema, SkillMovement, SkillRecastSchema, SkillTargetRule } from "../gen/shj/v1/world_combat_pb";
import { EntityAppearanceSchema, SelfStateSchema, WorldEventSchema } from "../gen/shj/v1/world_pb";
import { CooldownSyncSchema } from "../gen/shj/v1/world_combat_pb";
import { createWorldStore } from "../state/world";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "../state/world/testing/fixtures";
import { classSkillIdAt, readSkillBar, skillStageOf, type SkillBarInput } from "./hud-skills";
import { lookupCopy } from "../i18n";
import { attackRangeMmOf } from "./skill-display";

// 服务端在 SelfState.skills 下发的技能显示数据（DEC-2026-121、ISS-159）。
const SKILLS = [
  { skillId: "qmj_a0", nameKey: "loc.skill.qmj_a0.name", aimKind: SkillAimKind.TARGET, shape: ShapeKind.SINGLE, rangeMm: 2200, resourceId: "mp", cost: 0n },
  { skillId: "qmj_a1", nameKey: "loc.skill.qmj_a1.name", aimKind: SkillAimKind.DIRECTION, shape: ShapeKind.SECTOR, radiusMm: 2500, angleMdeg: 90000, rangeMm: 2500, resourceId: "mp", cost: 6n, cooldownMs: 6000, descriptionKey: "loc.skill.qmj_a1.name", damageType: "DIRECT", windupMs: 400, effectSummaryKey: "loc.skill.qmj_a0.name", damageMin: 120n, damageMax: 180n },
  { skillId: "qmj_a2", aimKind: SkillAimKind.DIRECTION, movement: SkillMovement.DASH, shape: ShapeKind.SINGLE, rangeMm: 6000, resourceId: "mp", cost: 13n },
  { skillId: "qmj_s2", aimKind: SkillAimKind.TARGET, movement: SkillMovement.DASH_TO_TARGET, shape: ShapeKind.SINGLE, rangeMm: 7000, resourceId: "mp", cost: 9n },
].map((d) => create(SkillDisplaySchema, d));

interface SelfOver {
  readonly mp?: bigint;
  readonly casting?: boolean;
  readonly life?: LifeState;
  readonly cooldowns?: readonly { skillId: string; readyAtUnixMs: bigint; totalMs: number }[];
  readonly skills?: typeof SKILLS;
  readonly recastWindows?: readonly { skillId: string; expiresAtUnixMs: bigint }[];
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
        skills: [...(over.skills ?? SKILLS)],
        cooldowns: over.cooldowns ? [...over.cooldowns] : [{ skillId: "qmj_a1", readyAtUnixMs: 1_003_000n, totalMs: 5000 }],
        recastWindows: over.recastWindows ? [...over.recastWindows] : [],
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

  // P2-A09：技能栏允许空格，切功法后不能用的技能被清出、格子位置不变；空格后面的技能不往前挪。
  it("中间有空格：其余技能留在原来的键上", () => {
    expect(classSkillIdAt({ equippedSkillIds: ["qmj_a1", "", "qmj_s2"] }, 0)).toBe("qmj_a1");
    expect(classSkillIdAt({ equippedSkillIds: ["qmj_a1", "", "qmj_s2"] }, 1)).toBeUndefined();
    expect(classSkillIdAt({ equippedSkillIds: ["qmj_a1", "", "qmj_s2"] }, 2)).toBe("qmj_s2");
    expect(classSkillIdAt({ equippedSkillIds: ["qmj_a1"] }, 3)).toBeUndefined();
  });

  it("基础冷却取服务端 SkillDisplay.cooldown_ms（只用于提示显示），没下发为 0（P1-C19）", () => {
    const [basic, a1] = readSkillBar(build().get(), INPUT).skills;
    expect(a1?.baseCooldownMs).toBe(6000);
    expect(basic?.baseCooldownMs).toBe(0);
  });

  // 技能提示新版式（总指挥 2026-12-02，S07c 字段 15–20）：描述、伤害类型、耗费、前摇、附加效果、预计伤害都取服务端下发值。
  it("提示数据照服务端下发：描述与效果走文案表，伤害类型原值，耗费、前摇、预计伤害范围", () => {
    const [, a1] = readSkillBar(build().get(), INPUT).skills;
    expect(a1?.tip).toEqual({ known: true, description: "破军斩", damageType: "DIRECT", cost: { resourceId: "mp", amount: 6 }, windupMs: 400, effect: "御剑普攻", damage: { min: 120, max: 180 } });
  });

  it("没下发的项为空：无描述、无伤害类型、耗费 0、瞬发、无效果；伤害上下限都为 0 时不给伤害", () => {
    const [basic] = readSkillBar(build().get(), INPUT).skills;
    expect(basic?.tip).toEqual({ known: true, description: null, damageType: null, cost: null, windupMs: 0, effect: null, damage: null });
  });

  // 总指挥 2026-12-02：其他门派的描述键会先下发、中文后补；缺文案的键不显示该行，不显示键名。
  it("描述或效果键在文案表里没有：当作没有，不显示键名", () => {
    const skills = SKILLS.map((d) => (d.skillId === "qmj_a1" ? create(SkillDisplaySchema, { ...d, descriptionKey: "loc.skill.zzz_x1.desc", effectSummaryKey: "loc.skill.zzz_x1.effect" }) : d));
    const [, a1] = readSkillBar(build({ skills }).get(), INPUT).skills;
    expect(a1?.tip.description).toBeNull();
    expect(a1?.tip.effect).toBeNull();
  });

  it("服务端没有该技能的显示数据：标为未知，前摇也未知", () => {
    const bar = readSkillBar(build({ skills: [] }).get(), INPUT).skills;
    expect(bar[1]?.tip.known).toBe(false);
    expect(bar[1]?.tip.windupMs).toBeNull();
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
    const cost = 9;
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

  it("距离、形状与耗费取服务端下发值（米 = 毫米 / 1000），不用客户端占位", () => {
    const skills = SKILLS.map((d) => (d.skillId === "qmj_s2" ? create(SkillDisplaySchema, { ...d, rangeMm: 9100, cost: 45n }) : d));
    const bar = readSkillBar(build({ skills }, [appearance(8n, 13000, 6000)]).get(), { ...INPUT, selected: 8n }).skills;
    expect(bar[3]).toMatchObject({ skillId: "qmj_s2", rangeM: 9.1, outOfRange: false, resourceShort: true });
    expect(bar[1]?.shape).toEqual({ kind: "sector", radiusM: 2.5, angleDeg: 90 });
    expect(bar[2]?.shape).toEqual({ kind: "dash", lengthM: 6 });
  });

  it("服务端下发的距离照用，0 不再当作未知（DEC-2026-131）；没有该技能的数据时不提示超距", () => {
    const skills = SKILLS.map((d) => (d.skillId === "qmj_s2" ? create(SkillDisplaySchema, { ...d, rangeMm: 0 }) : d)).filter((d) => d.skillId !== "qmj_a0");
    const bar = readSkillBar(build({ skills }, [appearance(8n, 40000, 6000)]).get(), { ...INPUT, selected: 8n }).skills;
    expect(bar[0]?.outOfRange).toBe(false);
    expect(bar[3]?.outOfRange).toBe(true);
  });

  it("普攻追击距离取下发的 range_mm；0 就是 0", () => {
    const zero = SKILLS.map((d) => (d.skillId === "qmj_a0" ? create(SkillDisplaySchema, { ...d, rangeMm: 0 }) : d));
    expect(attackRangeMmOf(build({ skills: zero }).get().self, "qmj_a0")).toBe(0);
    expect(attackRangeMmOf(build().get().self, "qmj_a0")).toBe(2200);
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

// P2-C12 接线：技能区直接取世界状态里的二段窗口（SelfState.recast_windows）与实体敌我（EntityAppearance.stance）。
describe("C12：目标规则、实体敌我与二段窗口", () => {
  const withRule = (skillId: string, targetRule: SkillTargetRule, extra: Record<string, unknown> = {}) =>
    SKILLS.map((d) => (d.skillId === skillId ? create(SkillDisplaySchema, { ...d, targetRule, ...extra }) : d));
  const s2Of = (bar: ReturnType<typeof readSkillBar>) => bar.skills.find((s) => s.skillId === "qmj_s2");
  const ally = create(EntityAppearanceSchema, { ...appearance(8n, 6000, 6000), stance: GroundAreaStance.FRIENDLY });

  it("友方或自己的技能没选中目标时不算缺目标（默认对自己），也不是攻击技能", () => {
    const bar = readSkillBar(build({ skills: withRule("qmj_s2", SkillTargetRule.ALLY_OR_SELF) }).get(), INPUT);
    expect(s2Of(bar)).toMatchObject({ noTarget: false, offensive: false });
  });

  it("敌方技能选中友方：按实体敌我判为需要敌方目标", () => {
    const store = build({ skills: withRule("qmj_s2", SkillTargetRule.ENEMY) }, [appearance(7n, 6500, 6000), ally]);
    const bar = readSkillBar(store.get(), { ...INPUT, selected: 8n });
    expect(s2Of(bar)).toMatchObject({ noTarget: true, targetBlock: "need_enemy" });
  });

  it("世界状态里开着的二段窗口进键面：剩余时间与窗口总长", () => {
    const recast = create(SkillRecastSchema, { windowMs: 4000, stage2SkillId: "qmj_s2", stage2TargetRule: SkillTargetRule.SELF, stage2AimKind: SkillAimKind.SELF });
    const store = build({ skills: withRule("qmj_s2", SkillTargetRule.ENEMY, { recast }), recastWindows: [{ skillId: "qmj_s2", expiresAtUnixMs: 1_003_050n }] });
    const bar = readSkillBar(store.get(), INPUT);
    expect(s2Of(bar)).toMatchObject({ recastLeftMs: 2100, recastTotalMs: 4000, noTarget: false });
  });
});

// P2-C12 接线：施放时用哪一段、带哪个目标，与键面同一份事实（skill-input 的 stageFor）。
describe("C12：施放段", () => {
  const withRule = (skillId: string, targetRule: SkillTargetRule, extra: Record<string, unknown> = {}) =>
    SKILLS.map((d) => (d.skillId === skillId ? create(SkillDisplaySchema, { ...d, targetRule, ...extra }) : d));

  it("友方或自己的技能没选中友方：带自己的实体 ID", () => {
    const store = build({ skills: withRule("qmj_s2", SkillTargetRule.ALLY_OR_SELF) });
    expect(skillStageOf(store.get(), INPUT, "qmj_s2")).toMatchObject({ aimKind: "target", targetId: 1n });
  });

  it("敌方技能选中友方：缺目标，带需要敌方目标的提示", () => {
    const ally = create(EntityAppearanceSchema, { ...appearance(8n, 6000, 6000), stance: GroundAreaStance.FRIENDLY });
    const store = build({ skills: withRule("qmj_s2", SkillTargetRule.ENEMY) }, [ally]);
    const stage = skillStageOf(store.get(), { ...INPUT, selected: 8n }, "qmj_s2");
    expect(stage?.targetId).toBeNull();
    expect(stage?.blockText).toBe(lookupCopy("loc.ui.hud.skill.need_enemy"));
  });

  it("二段窗口开着：用第二段的指向与距离", () => {
    const recast = create(SkillRecastSchema, { windowMs: 4000, stage2TargetRule: SkillTargetRule.GROUND_POINT, stage2AimKind: SkillAimKind.GROUND, stage2RangeMm: 9000 });
    const store = build({ skills: withRule("qmj_s2", SkillTargetRule.ENEMY, { recast }), recastWindows: [{ skillId: "qmj_s2", expiresAtUnixMs: 1_003_000n }] });
    expect(skillStageOf(store.get(), INPUT, "qmj_s2")).toMatchObject({ aimKind: "ground", rangeM: 9 });
  });

  it("旧服务端（没有目标规则、没有二段）：null，照旧口径提交", () => {
    expect(skillStageOf(build().get(), INPUT, "qmj_s2")).toBeNull();
  });
});
